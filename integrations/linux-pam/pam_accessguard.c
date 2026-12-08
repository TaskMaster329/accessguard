/*
 * pam_accessguard.so — thin PAM adapter.
 * Talks to AccessGuard agent over Unix socket. Fail closed.
 * Break-Glass local user bypasses Approval (agent decides via username match).
 */
#define _GNU_SOURCE
#include <security/pam_modules.h>
#include <security/pam_ext.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include <sys/socket.h>
#include <sys/un.h>
#include <errno.h>

#ifndef AG_SOCK
#define AG_SOCK "/var/run/accessguard/agent.sock"
#endif

static int ask_agent(pam_handle_t *pamh, const char *user, const char *auth_type) {
    int fd = socket(AF_UNIX, SOCK_STREAM, 0);
    if (fd < 0) {
        pam_syslog(pamh, LOG_ERR, "accessguard: socket failed (fail closed)");
        return PAM_AUTH_ERR;
    }
    struct sockaddr_un addr;
    memset(&addr, 0, sizeof(addr));
    addr.sun_family = AF_UNIX;
    strncpy(addr.sun_path, AG_SOCK, sizeof(addr.sun_path) - 1);
    if (connect(fd, (struct sockaddr *)&addr, sizeof(addr)) < 0) {
        pam_syslog(pamh, LOG_ERR, "accessguard: connect failed (fail closed): %s", strerror(errno));
        close(fd);
        return PAM_AUTH_ERR;
    }
    char req[512];
    snprintf(req, sizeof(req),
             "{\"action\":\"approve\",\"username\":\"%s\",\"domain\":\"\",\"auth_type\":\"%s\",\"source_ip\":\"\"}\n",
             user, auth_type);
    if (write(fd, req, strlen(req)) < 0) {
        close(fd);
        return PAM_AUTH_ERR;
    }
    char buf[256];
    ssize_t n = read(fd, buf, sizeof(buf) - 1);
    close(fd);
    if (n <= 0) {
        return PAM_AUTH_ERR;
    }
    buf[n] = 0;
    if (strstr(buf, "\"status\":\"APPROVED\"") != NULL) {
        return PAM_SUCCESS;
    }
    pam_syslog(pamh, LOG_NOTICE, "accessguard: denied response=%s", buf);
    return PAM_AUTH_ERR;
}

PAM_EXTERN int pam_sm_authenticate(pam_handle_t *pamh, int flags, int argc, const char **argv) {
    const char *user = NULL;
    if (pam_get_user(pamh, &user, NULL) != PAM_SUCCESS || user == NULL) {
        return PAM_AUTH_ERR;
    }
    const char *auth_type = "linux_local";
    for (int i = 0; i < argc; i++) {
        if (strncmp(argv[i], "auth_type=", 10) == 0) {
            auth_type = argv[i] + 10;
        }
    }
    /* Password verification is left to pam_unix (stacking). This module gates approval. */
    return ask_agent(pamh, user, auth_type);
}

PAM_EXTERN int pam_sm_setcred(pam_handle_t *pamh, int flags, int argc, const char **argv) {
    (void)pamh; (void)flags; (void)argc; (void)argv;
    return PAM_SUCCESS;
}

PAM_EXTERN int pam_sm_acct_mgmt(pam_handle_t *pamh, int flags, int argc, const char **argv) {
    (void)flags; (void)argc; (void)argv;
    const char *user = NULL;
    if (pam_get_user(pamh, &user, NULL) != PAM_SUCCESS || user == NULL) {
        return PAM_AUTH_ERR;
    }
    return ask_agent(pamh, user, "linux_acct");
}
