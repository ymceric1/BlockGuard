// SPDX-License-Identifier: GPL-2.0-only
// Guest-only smoke test. The initramfs creates the disposable paths below.
#define _GNU_SOURCE
#include <errno.h>
#include <fcntl.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <sys/stat.h>
#include <sys/wait.h>
#include <unistd.h>

#define CONTROL "/proc/blockguard"
#define FILE_A "/sandbox/data"
#define REQUIRE(test) do { if (!(test)) {dprintf(2,"TEST FAILED line %d: %s (errno=%d)\n",__LINE__,#test,errno);exit(1);} } while(0)

static int put(const char *text)
{
	int fd = open(CONTROL, O_WRONLY);
	if (fd < 0) return -1;
	int rc = write(fd,text,strlen(text));
	close(fd);
	return rc;
}

static void as_app(int uid)
{
	// Simulate an app preparing credentials before its effective UID becomes 0.
	REQUIRE(setresuid(uid,uid,0)==0);
	REQUIRE(setresuid(0,0,0)==0);
	REQUIRE(getuid()==0 && geteuid()==0);
}

static int child(int uid, int op)
{
	int pid=fork();
	REQUIRE(pid>=0);
	if(pid) {
		int s;
		REQUIRE(waitpid(pid,&s,0)==pid);
		return WIFEXITED(s) && WEXITSTATUS(s)==0;
	}
	as_app(uid);
	if (op==1) {
		REQUIRE(put("BG1\t1\t10001\t1\t3\t2\t3\np\t/sandbox\nd\t/dev/ram0\n0\t3\t3\n10002\t0\t3\n10003\t3\t0\n")>0);
		REQUIRE(put("BG1\t1\t10001\t2\t0\t0\t0\n")<0);
		REQUIRE(put("BG1\t2\t10001\t2\t1\t1\t1\np\t/not-present\n0\t1\t1\n")<0);
	} else if (op==2) {
		REQUIRE(open(FILE_A,O_RDONLY)>=0);
		REQUIRE(open(FILE_A,O_WRONLY)<0 && errno==EACCES);
		REQUIRE(open("/link",O_WRONLY)<0 && errno==EACCES);
		REQUIRE(open("/sandbox2/free",O_WRONLY)>=0);
		REQUIRE(open("/dev/alias",O_WRONLY)<0 && errno==EACCES);
		REQUIRE(open("/dev/ram0",O_RDONLY)>=0);
		REQUIRE(truncate(FILE_A,0)<0);
		REQUIRE(rename(FILE_A,"/moved")<0);
		REQUIRE(put("BG1\t2\t10001\t2\t0\t0\t0\n")<0);
		REQUIRE(open("/data/adb/blockguard/modified",O_WRONLY|O_CREAT,0600)<0);
		int pid=fork();
		if(pid==0)execl("/check","check","nested",NULL);
		int s;
		REQUIRE(pid>0 && waitpid(pid,&s,0)==pid && WIFEXITED(s) && !WEXITSTATUS(s));
	} else if (op==3) {
		REQUIRE(open(FILE_A,O_WRONLY)>=0);
		REQUIRE(open(FILE_A,O_RDONLY)<0 && errno==EACCES);
		REQUIRE(open("/dev/alias",O_RDONLY)<0 && errno==EACCES);
		char c;
		REQUIRE(read(9,&c,1)<0 && errno==EACCES);
		REQUIRE(mmap(NULL,4096,PROT_READ,MAP_PRIVATE,9,0)==MAP_FAILED);
	} else if(op==4) {
		REQUIRE(open(FILE_A,O_RDONLY)<0);
		REQUIRE(open(FILE_A,O_WRONLY)<0);
	} else if(op==5) {
		REQUIRE(put("BG1\t2\t10001\t2\t0\t0\t0\n")>0);
	} else {
		REQUIRE(open(FILE_A,O_RDWR)>=0);
	}
	exit(0);
}

int main(int argc, char **argv)
{
	REQUIRE(access("/guest-only",F_OK)==0);
	if(argc==2) return open(FILE_A,O_WRONLY)>=0 || errno!=EACCES;
	REQUIRE(dup2(open(FILE_A,O_RDONLY),9)==9);
	REQUIRE(child(10001,1));
	REQUIRE(put("BG1\t2\t10001\t2\t0\t0\t0\n")<0);
	REQUIRE(child(10002,2));
	REQUIRE(child(10003,3));
	REQUIRE(child(110002,4));
	REQUIRE(child(2000,4));
	REQUIRE(child(10001,5));
	REQUIRE(child(10002,6));
	puts("BLOCKGUARD_GUEST_PASS");
}
