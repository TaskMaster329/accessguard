/*
 * pam_accessguard.so — thin PAM adapter.
 * Talks to AccessGuard agent over Unix socket. Fail closed.
 * Break-Glass local user bypasses Approval (agent decides via username match).
 *
 * auth: asks agent for Approve (once per session).
 * account: reuses session result; does NOT create a second approval.
 */
#define _GNU_SOURCE
#include <security/pam_modules.h>
#include <security/pam_ext.h>
#include <syslog.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include <sys/socket.h>
#include <sys/un.h>
#include <errno.h>
#include <ctype.h>

#ifndef AG_SOCK
#define AG_SOCK "/var/run/accessguard/agent.sock"
#endif

#define AG_PAM_DATA "accessguard_auth_status"

static void json_escape(const char *in, char *out, size_t outsz) {
    size_t j = 0;
    if (!in) in = "";
    for (size_t i = 0; in[i] && j + 2 < outsz; i++) {
        unsigned char c = (unsigned char)in[i];
        if (c == '"' || c == '\\') {
            if (j + 3 >= outsz) break;
            out[j++] = '\\';
            out[j++] = (char)c;
        } else if (c < 0x20) {
            continue;
        } else {
            out[j++] = (char)c;
        }
    }
    out[j] = 0;
}

static int ask_agent(pam_handle_t *pamh, const char *user, const char *auth_type, const char *source_ip) {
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
        pam_syslog(pamh, LOG_ERR, "accessguard: connect %s failed (fail closed): %s", AG_SOCK, strerror(errno));
        close(fd);
        return PAM_AUTH_ERR;
    }

    char user_esc[256], auth_esc[128], ip_esc[128];
    json_escape(user, user_esc, sizeof(user_esc));
    json_escape(auth_type ? auth_type : "linux_local", auth_esc, sizeof(auth_esc));
    json_escape(source_ip ? source_ip : "", ip_esc, sizeof(ip_esc));

    char req[1024];
    int nreq = snprintf(req, sizeof(req),
        "{\"action\":\"approve\",\"username\":\"%s\",\"domain\":\"\",\"auth_type\":\"%s\",\"source_ip\":\"%s\"}\n",
        user_esc, auth_esc, ip_esc);
    if (nreq <= 0 || (size_t)nreq >= sizeof(req)) {
        close(fd);
        return PAM_AUTH_ERR;
    }
    if (write(fd, req, (size_t)nreq) < 0) {
        pam_syslog(pamh, LOG_ERR, "accessguard: write failed (fail closed)");
        close(fd);
        return PAM_AUTH_ERR;
    }

    char buf[512];
    ssize_t n = read(fd, buf, sizeof(buf) - 1);
    close(fd);
    if (n <= 0) {
        pam_syslog(pamh, LOG_ERR, "accessguard: empty agent response (fail closed)");
        return PAM_AUTH_ERR;
    }
    buf[n] = 0;
    if (strstr(buf, "\"status\":\"APPROVED\"") != NULL) {
        return PAM_SUCCESS;
    }
    pam_syslog(pamh, LOG_NOTICE, "accessguard: denied response=%s", buf);
    return PAM_AUTH_ERR;
}

static void pam_data_cleanup(pam_handle_t *pamh, void *data, int error_status) {
    (void)pamh;
    (void)error_status;
    free(data);
}

PAM_EXTERN int pam_sm_authenticate(pam_handle_t *pamh, int flags, int argc, const char **argv) {
    (void)flags;
    const char *user = NULL;
    if (pam_get_user(pamh, &user, NULL) != PAM_SUCCESS || user == NULL || !*user) {
        return PAM_AUTH_ERR;
    }
    const char *auth_type = "linux_local";
    for (int i = 0; i < argc; i++) {
        if (strncmp(argv[i], "auth_type=", 10) == 0) {
            auth_type = argv[i] + 10;
        }
    }
    const char *rhost = NULL;
    (void)pam_get_item(pamh, PAM_RHOST, (const void **)&rhost);

    int rc = ask_agent(pamh, user, auth_type, rhost);
    char *mark = strdup(rc == PAM_SUCCESS ? "APPROVED" : "DENIED");
    if (mark) {
        pam_set_data(pamh, AG_PAM_DATA, mark, pam_data_cleanup);
    }
    return rc;
}

PAM_EXTERN int pam_sm_setcred(pam_handle_t *pamh, int flags, int argc, const char **argv) {
    (void)pamh; (void)flags; (void)argc; (void)argv;
    return PAM_SUCCESS;
}

PAM_EXTERN int pam_sm_acct_mgmt(pam_handle_t *pamh, int flags, int argc, const char **argv) {
    (void)flags; (void)argc; (void)argv;
    const void *data = NULL;
    if (pam_get_data(pamh, AG_PAM_DATA, &data) == PAM_SUCCESS && data != NULL) {
        if (strcmp((const char *)data, "APPROVED") == 0) {
            return PAM_SUCCESS;
        }
        return PAM_AUTH_ERR;
    }
    /* Fallback if account-only stack: ask once. */
    const char *user = NULL;
    if (pam_get_user(pamh, &user, NULL) != PAM_SUCCESS || user == NULL) {
        return PAM_AUTH_ERR;
    }
    const char *rhost = NULL;
    (void)pam_get_item(pamh, PAM_RHOST, (const void **)&rhost);
    return ask_agent(pamh, user, "linux_acct", rhost);
}
