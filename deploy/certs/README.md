# TLS certificates

Place `tls.crt` and `tls.key` here for nginx.

For local/dev:

```bash
openssl req -x509 -nodes -newkey rsa:2048 \
  -keyout tls.key -out tls.crt -days 825 \
  -subj "/CN=localhost"
```

For production, use your corporate PKI.
