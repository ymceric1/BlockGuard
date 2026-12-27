/* SPDX-License-Identifier: GPL-2.0-only */
#ifndef _BLOCKGUARD_H
#define _BLOCKGUARD_H

#include <linux/cred.h>
#include <linux/fs.h>
#include <linux/path.h>
#include <linux/rcupdate.h>

#define BG_TARGETS 32
#define BG_RULES 129 /* including the fallback */
#define BG_MAX_PATH 384
#define BG_MAX_FRAME 32768
#define BG_EVENTS 12
#define BG_PRIVATE 2

#define BG_ON 1
#define BG_HARDEN 2
#define BG_ROOT 4 /* only for a session started by the manager */

#define BG_READ 1
#define BG_WRITE 2
#define BG_POWER 4
#define BG_INTERNAL 32
#define BG_CAPABILITY 33

enum bg_kind { BG_ALL, BG_DEVICE, BG_PATH };

struct bg_target {
	enum bg_kind kind;
	struct path path;
	dev_t device;
};

struct bg_rule {
	u32 uid;
	u32 read;
	u32 write;
};

/* Immutable from publication until the last RCU reader has finished. */
struct bg_policy {
	u32 generation, owner, revision, flags;
	u32 targets, rules;
	struct bg_target target[BG_TARGETS];
	struct bg_rule rule[BG_RULES];
	struct path internal[BG_PRIVATE];
};

static inline bool bg_app(u32 uid)
{
	return uid == 2000 || uid % 100000 >= 10000;
}

extern struct bg_policy __rcu *bg_active;
u32 bg_origin(const struct cred *cred);
void bg_record(u32 generation, u32 uid, unsigned int access, unsigned int index);
void __init bg_start_control(void);

#endif
