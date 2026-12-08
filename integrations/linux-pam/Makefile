CFLAGS ?= -O2 -fPIC -Wall -Wextra
LDFLAGS ?= -shared
PAM_LIBS ?= -lpam

all: pam_accessguard.so

pam_accessguard.so: pam_accessguard.c
	$(CC) $(CFLAGS) $(LDFLAGS) -o $@ $< $(PAM_LIBS)

install: pam_accessguard.so
	install -m 755 pam_accessguard.so /lib/$(shell dpkg-architecture -qDEB_HOST_MULTIARCH 2>/dev/null || echo x86_64-linux-gnu)/security/pam_accessguard.so || \
	  install -m 755 pam_accessguard.so /lib64/security/pam_accessguard.so

clean:
	rm -f pam_accessguard.so

.PHONY: all install clean
