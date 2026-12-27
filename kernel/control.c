// SPDX-License-Identifier: GPL-2.0-only
/* One authenticated proc write is one complete replacement. No partial edits. */
#include <linux/init.h>
#include <linux/ktime.h>
#include <linux/mutex.h>
#include <linux/namei.h>
#include <linux/proc_fs.h>
#include <linux/seq_file.h>
#include <linux/slab.h>
#include <linux/uaccess.h>
#include "guard.h"

struct bg_policy __rcu *bg_active;
static DEFINE_MUTEX(bg_writer);
static bool bg_started __initdata;

struct bg_event {
	u64 at;
	u32 generation, uid, access, target;
};

static DEFINE_SPINLOCK(bg_log_lock);
static struct bg_event bg_log[BG_EVENTS];
static unsigned int bg_head;
static u64 bg_reads, bg_writes, bg_powers;

void bg_record(u32 generation, u32 uid, unsigned int access, unsigned int index)
{
	struct bg_event e = { ktime_get_boottime_seconds(), generation, uid, access, index };
	unsigned long flags;

	spin_lock_irqsave(&bg_log_lock, flags);
	bg_reads += !!(access & BG_READ);
	bg_writes += !!(access & BG_WRITE);
	bg_powers += !!(access & BG_POWER);
	bg_log[bg_head] = e;
	bg_head = (bg_head + 1) % BG_EVENTS;
	spin_unlock_irqrestore(&bg_log_lock, flags);
}

static int bg_show(struct seq_file *s, void *unused)
{
	struct bg_event copy[BG_EVENTS];
	const struct bg_policy *p;
	u32 origin = bg_origin(current_cred());
	u64 reads, writes, powers;
	unsigned int i, head;
	unsigned long flags;
	bool comma = false;

	if (!uid_eq(current_euid(), GLOBAL_ROOT_UID))
		return -EACCES;
	rcu_read_lock();
	p = rcu_dereference(bg_active);
	if (origin && (!p || origin != p->owner)) {
		rcu_read_unlock();
		return -EACCES;
	}
	seq_printf(s, "{\"abi\":1,\"origin\":%u,\"owner\":%u,\"generation\":%u,"
		   "\"revision\":%u,\"flags\":%u,\"targets\":%u,\"rules\":%u,",
		   origin, p ? p->owner : 0, p ? p->generation : 0,
		   p ? p->revision : 0, p ? p->flags : 0, p ? p->targets : 0,
		   p ? p->rules : 0);
	rcu_read_unlock();

	spin_lock_irqsave(&bg_log_lock, flags);
	reads = bg_reads;
	writes = bg_writes;
	powers = bg_powers;
	head = bg_head;
	memcpy(copy, bg_log, sizeof(copy));
	spin_unlock_irqrestore(&bg_log_lock, flags);

	seq_printf(s, "\"deniedRead\":%llu,\"deniedWrite\":%llu,\"deniedPower\":%llu,"
		   "\"uptime\":%llu,\"events\":[", reads, writes, powers,
		   ktime_get_boottime_seconds());
	for (i = 0; i < BG_EVENTS; ++i) {
		struct bg_event *e = &copy[(head + BG_EVENTS - 1 - i) % BG_EVENTS];

		if (!e->generation)
			continue;
		seq_printf(s, "%s{\"at\":%llu,\"generation\":%u,\"uid\":%u,"
			   "\"access\":%u,\"target\":%u}", comma ? "," : "",
			   e->at, e->generation, e->uid, e->access, e->target);
		comma = true;
	}
	seq_puts(s, "]}\n");
	return 0;
}

static void bg_destroy(struct bg_policy *p)
{
	unsigned int i;

	if (!p)
		return;
	for (i = 0; i < BG_TARGETS; i++)
		if (p->target[i].path.dentry)
			path_put(&p->target[i].path);
	for (i = 0; i < BG_PRIVATE; i++)
		if (p->internal[i].dentry)
			path_put(&p->internal[i]);
	kfree(p);
}

static int bg_number(char **line, u32 *out)
{
	char *tok = strsep(line, "\t");

	if (!tok || !*tok || strspn(tok, "0123456789") != strlen(tok))
		return -EINVAL;
	return kstrtou32(tok, 10, out);
}

static int bg_target_parse(char *line, struct bg_target *t)
{
	char *kind = strsep(&line, "\t");
	struct path path;
	struct inode *inode;
	int ret;

	if (!kind || !line || !*line || strlen(kind) != 1)
		return -EINVAL;
	if (*kind == 'a' && !strcmp(line, "*")) {
		t->kind = BG_ALL;
		return 0;
	}
	if ((*kind != 'p' && *kind != 'd') || *line != '/' || !line[1] ||
	    strlen(line) > BG_MAX_PATH || strpbrk(line, "\t\r") ||
	    strstr(line, "//") || strstr(line, "/./") || strstr(line, "/../") ||
	    !strcmp(kbasename(line), ".") || !strcmp(kbasename(line), ".."))
		return -EINVAL;
	ret = kern_path(line, LOOKUP_FOLLOW, &path);
	if (ret)
		return ret;
	inode = d_inode(path.dentry);
	if (S_ISBLK(inode->i_mode) != (*kind == 'd')) {
		path_put(&path);
		return -ENOTBLK;
	}
	if (*kind == 'd') {
		t->kind = BG_DEVICE;
		t->device = inode->i_rdev;
		path_put(&path);
	} else {
		t->kind = BG_PATH;
		t->path = path;
	}
	return 0;
}

static int bg_compile(char *data, struct bg_policy *p, const struct bg_policy *old)
{
	static const char * const private[] = {
		"/data/adb/blockguard", "/data/adb/modules/blockguard"
	};
	char *line = strsep(&data, "\n");
	char *magic = strsep(&line, "\t");
	u32 expected, mask, i;
	int ret;

	if (!magic || strcmp(magic, "BG1") ||
	    bg_number(&line, &expected) || bg_number(&line, &p->owner) ||
	    bg_number(&line, &p->revision) || bg_number(&line, &p->flags) ||
	    bg_number(&line, &p->targets) || bg_number(&line, &p->rules) || line)
		return -EINVAL;
	if (expected != (old ? old->generation : 0))
		return -EAGAIN;
	if (p->owner < 10000 || p->owner > 19999 || (old && p->owner != old->owner))
		return -EPERM;
	if (p->targets > BG_TARGETS || p->rules > BG_RULES ||
	    (p->flags & ~(BG_ON | BG_HARDEN | BG_ROOT)) ||
	    (!old && (p->flags & BG_ROOT)))
		return -EINVAL;

	p->generation = expected + 1;
	if (!p->generation)
		return -EOVERFLOW;
	if (!(p->flags & BG_ON)) {
		if (p->flags || p->targets || p->rules)
			return -EINVAL;
	} else if (!p->targets || !p->rules) {
		return -EINVAL;
	}
	for (i = 0; i < p->targets; i++) {
		ret = bg_target_parse(strsep(&data, "\n"), &p->target[i]);
		if (ret)
			return ret;
	}
	mask = p->targets == 32 ? U32_MAX : (1U << p->targets) - 1;
	for (i = 0; i < p->rules; i++) {
		struct bg_rule *r = &p->rule[i];

		line = strsep(&data, "\n");
		if (bg_number(&line, &r->uid) || bg_number(&line, &r->read) ||
		    bg_number(&line, &r->write) || line ||
		    ((r->read | r->write) & ~mask))
			return -EINVAL;
		if (i == 0 ? r->uid != 0 :
		    (!bg_app(r->uid) || r->uid == p->owner || r->uid <= p->rule[i - 1].uid))
			return -EINVAL;
	}
	if (!data || *data)
		return -EINVAL;

	/* The management code and policy remain write-protected while paused. */
	BUILD_BUG_ON(ARRAY_SIZE(private) != BG_PRIVATE);
	for (i = 0; i < BG_PRIVATE; i++) {
		struct path path;

		ret = kern_path(private[i], LOOKUP_FOLLOW | LOOKUP_DIRECTORY, &path);
		if (ret)
			return ret;
		p->internal[i] = path;
	}
	return 0;
}

static ssize_t bg_write(struct file *file, const char __user *buf,
			size_t len, loff_t *pos)
{
	struct bg_policy *old, *next = NULL;
	u32 origin = bg_origin(current_cred());
	char *frame;
	int ret = -EPERM;

	if (!uid_eq(current_euid(), GLOBAL_ROOT_UID))
		return -EPERM;
	if (*pos || len < 4 || len > BG_MAX_FRAME)
		return -EINVAL;
	frame = memdup_user_nul(buf, len);
	if (IS_ERR(frame))
		return PTR_ERR(frame);
	if (frame[len - 1] != '\n' || memchr(frame, 0, len)) {
		kfree(frame);
		return -EINVAL;
	}

	mutex_lock(&bg_writer);
	old = rcu_dereference_protected(bg_active, lockdep_is_held(&bg_writer));
	/* Only boot root can bind. From then on even another UID 0 is refused. */
	if (old ? origin != old->owner : origin != 0)
		goto out;
	next = kzalloc(sizeof(*next), GFP_KERNEL);
	if (!next) {
		ret = -ENOMEM;
		goto out;
	}
	ret = bg_compile(frame, next, old);
	if (ret)
		goto out;
	rcu_assign_pointer(bg_active, next);
	next = NULL;
	synchronize_rcu();
	bg_destroy(old);
	*pos = len;
out:
	mutex_unlock(&bg_writer);
	bg_destroy(next);
	kfree(frame);
	return ret ? ret : len;
}

static int bg_open(struct inode *inode, struct file *file)
{
	return single_open(file, bg_show, NULL);
}

static const struct proc_ops bg_ops = {
	.proc_open = bg_open,
	.proc_read = seq_read,
	.proc_lseek = seq_lseek,
	.proc_release = single_release,
	.proc_write = bg_write,
};

void __init bg_start_control(void)
{
	bg_started = true;
}

static int __init bg_proc_init(void)
{
	if (bg_started && !proc_create("blockguard", 0600, NULL, &bg_ops))
		return -ENOMEM;
	return 0;
}
fs_initcall(bg_proc_init);
