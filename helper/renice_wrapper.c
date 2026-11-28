/*
 * SPDX-License-Identifier: MIT
 *
 * better-bazzite 的提权包装器：由 sudoers.d/better-bazzite 白名单允许普通用户
 * 以 root 执行。只接受严格校验过的 "<pid> <nice>"，然后调用 setpriority()。
 * 不接受任何选项、环境变量或 shell 解释，避免 sudo 白名单被绕过。
 */

#include <errno.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/resource.h>
#include <sys/types.h>

static int parse_long(const char *text, long *out) {
    char *end = NULL;
    long value;

    errno = 0;
    value = strtol(text, &end, 10);
    if (errno != 0 || end == text || *end != '\0') {
        return -1;
    }
    *out = value;
    return 0;
}

int main(int argc, char **argv) {
    long pid;
    long nice_value;

    if (argc != 3) {
        fprintf(stderr, "usage: renice-wrapper <pid> <nice>\n");
        return 2;
    }
    if (parse_long(argv[1], &pid) != 0 || pid < 2) {
        fprintf(stderr, "invalid pid: %s\n", argv[1]);
        return 2;
    }
    if (parse_long(argv[2], &nice_value) != 0 || nice_value < -10 || nice_value > 19) {
        fprintf(stderr, "invalid nice: %s (must be -10..19)\n", argv[2]);
        return 2;
    }

    if (setpriority(PRIO_PROCESS, (id_t)pid, (int)nice_value) == -1) {
        fprintf(stderr, "setpriority(%ld, %ld) failed: %s\n",
                pid, nice_value, strerror(errno));
        return 1;
    }
    return 0;
}
