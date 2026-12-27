// SPDX-License-Identifier: GPL-2.0-only
/* BlockGuard is a deny-only, stackable LSM. No runtime hook replacement. */
#include <linux/capability.h>
#include <linux/init.h>
#include <linux/lsm_hooks.h>
#include <linux/mm.h>
#include <linux/mman.h>
#include <linux/ptrace.h>
#include <linux/sched.h>
#include <linux/security.h>
#include "compat.h"
#include "guard.h"

struct bg_cred {
	u32 origin;
};

static struct lsm_blob_sizes bg_sizes __ro_after_init = {
	.lbs_cred = sizeof(struct bg_cred),
};

static struct bg_cred *bg_blob(const struct cred *c)
{
	return c->security + bg_sizes.lbs_cred;
}

u32 bg_origin(const struct cred *c)
{
	u32 uid = __kuid_val(c->uid);
	u32 origin = c->security ? bg_blob(c)->origin : 0;

	return origin ? origin : (bg_app(uid) ? uid : 0);
}

/*
 * Zygote starts outside the app UID range. Once an app or adb shell is
 * preparing new credentials (including KernelSU's prepare_creds), label
 * that copy before su changes uid. Never overwrite the first origin.
 * fork shares or copies credentials, exec prepares a new copy.
 */
static void bg_transfer(struct cred *new, const struct cred *old)
{
	bg_blob(new)->origin = bg_origin(old);
}

static int bg_prepare(struct cred *new, const struct cred *old, gfp_t gfp)
{
	bg_transfer(new, old);
	return 0;
}

static const struct bg_rule *bg_lookup(const struct bg_policy *p, u32 uid)
{
	unsigned int lo = 1, hi = p->rules;

	while (lo < hi) {
		unsigned int mid = lo + (hi - lo) / 2;
		const struct bg_rule *r = &p->rule[mid];

		if (r->uid == uid)
			return r;
		if (r->uid < uid)
			lo = mid + 1;
		else
			hi = mid;
	}
	return &p->rule[0];
}

/*
 * Pin resolved anchors, never compare the process's spoofable path string.
 * An exact inode also covers hardlinks. Dentry ancestry covers bind mounts
 * on the same filesystem. A file's full path can also cover child mounts.
 */
static bool bg_under(const struct path *anchor, struct dentry *d,
		     const struct path *path, bool changing_name)
{
	struct dentry *root = anchor->dentry;

	if (root->d_sb == d->d_sb) {
		if (d_inode(root) == d_inode(d) || is_subdir(d, root))
			return true;
		if (changing_name && d_is_dir(d) && is_subdir(root, d))
			return true;
	}
	return path && path->mnt != anchor->mnt && path_is_under(path, anchor);
}

static bool bg_matches(const struct bg_target *t, struct dentry *d,
		       const struct path *path, bool changing_name)
{
	const struct inode *inode = d_inode(d);

	if (t->kind == BG_PATH)
		return bg_under(&t->path, d, path, changing_name);
	if (!inode || !S_ISBLK(inode->i_mode))
		return false;
	return t->kind == BG_ALL || t->device == inode->i_rdev;
}

static int bg_check(struct dentry *d, const struct path *path,
		    unsigned int access, bool changing_name)
{
	const struct bg_policy *p;
	const struct bg_rule *r;
	u32 uid, i, candidates, denied;
	int ret = 0;

	if (!access || !d || !rcu_access_pointer(bg_active))
		return 0;
	uid = bg_origin(current_cred());
	rcu_read_lock();
	p = rcu_dereference(bg_active);
	if (!p || uid == p->owner)
		goto out;
	if (!uid && (!(p->flags & BG_ROOT) ||
		     !uid_eq(current_euid(), GLOBAL_ROOT_UID) || !current->mm))
		goto out;

	if (access & BG_WRITE) {
		for (i = 0; i < BG_PRIVATE; i++)
			if (bg_under(&p->internal[i], d, path, changing_name)) {
				bg_record(p->generation, uid, BG_WRITE, BG_INTERNAL);
				ret = -EACCES;
				goto out;
			}
	}
	if (!(p->flags & BG_ON))
		goto out;
	r = bg_lookup(p, uid);
	candidates = ((access & BG_READ) ? r->read : 0) |
		     ((access & BG_WRITE) ? r->write : 0);
	while (candidates) {
		i = __ffs(candidates);
		candidates &= candidates - 1;
		if (!bg_matches(&p->target[i], d, path, changing_name))
			continue;
		denied = (r->read & BIT(i) ? BG_READ : 0) |
			 (r->write & BIT(i) ? BG_WRITE : 0);
		bg_record(p->generation, uid, denied & access, i);
		ret = -EACCES;
		break;
	}
out:
	rcu_read_unlock();
	return ret;
}

static int bg_file(struct file *f, unsigned int access)
{
	return f ? bg_check(f->f_path.dentry, &f->f_path, access, false) : 0;
}

static int bg_open_file(struct file *f)
{
	unsigned int access = 0;

	if (f->f_mode & FMODE_READ)
		access |= BG_READ;
	if ((f->f_mode & FMODE_WRITE) || (f->f_flags & O_TRUNC))
		access |= BG_WRITE;
	return bg_file(f, access);
}

static int bg_permission(struct file *f, int mask)
{
	unsigned int access = 0;

	if (mask & (MAY_READ | MAY_EXEC))
		access |= BG_READ;
	if (mask & (MAY_WRITE | MAY_APPEND))
		access |= BG_WRITE;
	return bg_file(f, access);
}

static int bg_ioctl(struct file *f, unsigned int cmd, unsigned long arg)
{
	/* The encoded argument direction does not describe device effects. */
	return bg_file(f, BG_READ | BG_WRITE);
}

static int bg_mmap(struct file *f, unsigned long req, unsigned long prot,
		   unsigned long flags)
{
	unsigned int access = BG_READ;

	if ((flags & MAP_SHARED) && ((req | prot) & PROT_WRITE))
		access |= BG_WRITE;
	return bg_file(f, access);
}

static int bg_mprotect(struct vm_area_struct *vma, unsigned long req,
		       unsigned long prot)
{
	unsigned int access = BG_READ;

	if ((vma->vm_flags & VM_SHARED) && ((req | prot) & PROT_WRITE))
		access |= BG_WRITE;
	return bg_file(vma->vm_file, access);
}

#ifdef BG_HAS_TRUNCATE
static int bg_truncate(struct file *f)
{
	return bg_file(f, BG_WRITE);
}
#endif

static int bg_setattr(
#ifdef BG_HAS_IDMAP
		struct mnt_idmap *idmap,
#endif
		struct dentry *d, struct iattr *attr)
{
	return bg_check(d, NULL, BG_WRITE, false);
}

#if defined(BG_XATTR_IDMAP)
#define BG_XATTR_ARG struct mnt_idmap *idmap,
#elif defined(BG_XATTR_USERNS)
#define BG_XATTR_ARG struct user_namespace *userns,
#else
#define BG_XATTR_ARG
#endif

static int bg_setxattr(BG_XATTR_ARG struct dentry *d, const char *name,
		       const void *value, size_t size, int flags)
{
	return bg_check(d, NULL, BG_WRITE, false);
}

static int bg_removexattr(BG_XATTR_ARG struct dentry *d, const char *name)
{
	return bg_check(d, NULL, BG_WRITE, false);
}

static int bg_create(struct inode *dir, struct dentry *d, umode_t mode)
{
	return bg_check(d, NULL, BG_WRITE, false);
}

static int bg_mknod(struct inode *dir, struct dentry *d, umode_t mode, dev_t dev)
{
	return bg_check(d, NULL, BG_WRITE, false);
}

static int bg_symlink(struct inode *dir, struct dentry *d, const char *name)
{
	return bg_check(d, NULL, BG_WRITE, false);
}

static int bg_remove(struct inode *dir, struct dentry *d)
{
	return bg_check(d, NULL, BG_WRITE, true);
}

static int bg_link(struct dentry *from, struct inode *dir, struct dentry *to)
{
	/* A new alias must not move a denied read outside a protected tree. */
	return bg_check(from, NULL, BG_READ | BG_WRITE, false) ?:
	       bg_check(to, NULL, BG_WRITE, false);
}

static int bg_rename(struct inode *old_dir, struct dentry *from,
		     struct inode *new_dir, struct dentry *to)
{
	return bg_check(from, NULL, BG_READ | BG_WRITE, true) ?:
	       bg_check(to, NULL, BG_READ | BG_WRITE, true);
}

static int bg_power(const struct cred *cred)
{
	const struct bg_policy *p;
	u32 uid;
	int ret = 0;

	if (!rcu_access_pointer(bg_active))
		return 0;
	uid = bg_origin(cred);
	if (!uid)
		return 0;
	rcu_read_lock();
	p = rcu_dereference(bg_active);
	if (p && (p->flags & BG_HARDEN) && uid != p->owner) {
		bg_record(p->generation, uid, BG_POWER, BG_CAPABILITY);
		ret = -EPERM;
	}
	rcu_read_unlock();
	return ret;
}

static int bg_capable(const struct cred *cred, struct user_namespace *ns,
		      int cap, unsigned int opts)
{
	switch (cap) {
	case CAP_SYS_ADMIN:
	case CAP_SYS_RAWIO:
	case CAP_SYS_MODULE:
	case CAP_SYS_PTRACE:
	case CAP_SYS_BOOT:
	case CAP_MAC_ADMIN:
	case CAP_PERFMON:
	case CAP_BPF:
		return bg_power(cred);
	default:
		return 0;
	}
}

static int bg_ptrace(struct task_struct *child, unsigned int mode)
{
	/* Includes cross-process memory access. Leave simple /proc reads alone. */
	if ((mode & PTRACE_MODE_ATTACH) && !same_thread_group(current, child))
		return bg_power(current_cred());
	return 0;
}

static struct security_hook_list bg_hooks[] __ro_after_init = {
	LSM_HOOK_INIT(cred_prepare, bg_prepare),
	LSM_HOOK_INIT(cred_transfer, bg_transfer),
	LSM_HOOK_INIT(file_open, bg_open_file),
	LSM_HOOK_INIT(file_permission, bg_permission),
	LSM_HOOK_INIT(file_receive, bg_open_file),
	LSM_HOOK_INIT(file_ioctl, bg_ioctl),
#ifdef BG_HAS_COMPAT_IOCTL
	LSM_HOOK_INIT(file_ioctl_compat, bg_ioctl),
#endif
#ifdef BG_HAS_TRUNCATE
	LSM_HOOK_INIT(file_truncate, bg_truncate),
#endif
	LSM_HOOK_INIT(mmap_file, bg_mmap),
	LSM_HOOK_INIT(file_mprotect, bg_mprotect),
	LSM_HOOK_INIT(inode_setattr, bg_setattr),
	LSM_HOOK_INIT(inode_setxattr, bg_setxattr),
	LSM_HOOK_INIT(inode_removexattr, bg_removexattr),
	LSM_HOOK_INIT(inode_create, bg_create),
	LSM_HOOK_INIT(inode_mkdir, bg_create),
	LSM_HOOK_INIT(inode_mknod, bg_mknod),
	LSM_HOOK_INIT(inode_symlink, bg_symlink),
	LSM_HOOK_INIT(inode_unlink, bg_remove),
	LSM_HOOK_INIT(inode_rmdir, bg_remove),
	LSM_HOOK_INIT(inode_link, bg_link),
	LSM_HOOK_INIT(inode_rename, bg_rename),
	LSM_HOOK_INIT(capable, bg_capable),
	LSM_HOOK_INIT(ptrace_access_check, bg_ptrace),
};

#ifdef BG_HAS_LSM_ID
/* Private ID for this in-tree build. It is not allocated by upstream. */
static const struct lsm_id bg_id = {
	.name = "blockguard",
	.id = 0x42474c53,
};
#endif

static int __init bg_init(void)
{
#ifdef BG_HAS_LSM_ID
	security_add_hooks(bg_hooks, ARRAY_SIZE(bg_hooks), &bg_id);
#else
	security_add_hooks(bg_hooks, ARRAY_SIZE(bg_hooks), "blockguard");
#endif
	bg_start_control();
	return 0;
}

DEFINE_LSM(blockguard) = {
	.name = "blockguard",
	.blobs = &bg_sizes,
	.init = bg_init,
};
