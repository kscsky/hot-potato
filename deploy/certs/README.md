# TLS certificates

Production nginx expects these two files in this directory:

- `fullchain.pem`
- `privkey.pem`

Install certificates from your CA, or generate a local self-signed pair for a
smoke deployment:

```bash
bash scripts/gen-self-signed-cert.sh hotpotato.example.com deploy/certs
```

Self-signed certificates are only for rehearsal; browsers will show a warning.
Never commit real private keys.
