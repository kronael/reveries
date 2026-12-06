# Reveries development deployment

This playbook manages the `reveries_dev.service` Compose owner at
`/srv/data/reveries_dev`. It does not manage the two proxies in front of it:
the public route goes through two nginx proxies in front of the host; the inner
one forwards `/` to `http://127.0.0.1:49179`.
`reveries_public_url` supplies provider callback URLs, the session-cookie path and the trusted origin for writes.
The server accepts any Host header; its sign-in gate controls gallery access.
See [installation](../../INSTALL.md) for general setup and
[authentication](../../ARCHITECTURE.md#authentication-and-access-scope) for access rules.

The role preserves the photo source, credits, index, database, events,
and storage paths. Collections and tags remain in `events.db`. The role refuses
to continue if the durable files or the 176-photo source library are absent.
The gallery downloads the GeoNames extract into `geonames/` under the data
root on its first extraction, for offline place names.
`reveries_trusted_proxies` (default empty) lists the proxy networks written to
`server.auth.trustedProxies`, so the password limit counts the client address.

The role starts two host-network services. The container proxy reaches
Reveries on host port `49179`, bound to `0.0.0.0`. One inference container
binds `127.0.0.1:49180` and serves the embeddings sub-app at `/embeddings` and
the vision sub-app at `/vision`. The server imports sources on start and
watches for changes, so both sub-apps must stay online: the app default
`INFERENCE_APPS=embeddings,vision` applies. The
container is limited to 3 GiB (`reveries_inference_memory`).

Both images require their full immutable IDs and the same source commit.
The role verifies the IDs, source labels, and entrypoints before it changes a file.
Keep host-specific values (owner, group, public URL) in a vars file outside the repository.

Run the syntax check without changing the host:

```sh
ansible-playbook -i localhost, -c local \
  deploy/ansible/reveries.yml --syntax-check
```

Build and verify the Reveries image, then read its exact identity from Docker:

```sh
export REVERIES_IMAGE_ID="$(sudo docker image inspect reveries:local \
  --format '{{.Id}}')"
export REVERIES_SOURCE_COMMIT="$(sudo docker image inspect reveries:local \
  --format '{{index .Config.Labels "org.opencontainers.image.revision"}}')"
export REVERIES_INFERENCE_IMAGE_ID="$(sudo docker image inspect reveries-inference:local \
  --format '{{.Id}}')"
export REVERIES_INFERENCE_SOURCE_COMMIT="$(sudo docker image inspect reveries-inference:local \
  --format '{{index .Config.Labels "org.opencontainers.image.revision"}}')"
```

The apply commands use `--diff`, which prints the rendered configuration,
including any provider client secrets, and the first admin's password hash.
Do not save or share that output. The role installs the configuration and its
backups with mode `0600`.

Apply the same reviewed values twice. The second recap must report
`changed=0`:

```sh
sudo ansible-playbook -i localhost, -c local deploy/ansible/reveries.yml \
  -e @"$HOME/.config/reveries/deploy-dev.yml" \
  -e "reveries_image_id=$REVERIES_IMAGE_ID" \
  -e "reveries_source_commit=$REVERIES_SOURCE_COMMIT" \
  -e "reveries_inference_image_id=$REVERIES_INFERENCE_IMAGE_ID" \
  -e "reveries_inference_source_commit=$REVERIES_INFERENCE_SOURCE_COMMIT" --diff
sudo ansible-playbook -i localhost, -c local deploy/ansible/reveries.yml \
  -e @"$HOME/.config/reveries/deploy-dev.yml" \
  -e "reveries_image_id=$REVERIES_IMAGE_ID" \
  -e "reveries_source_commit=$REVERIES_SOURCE_COMMIT" \
  -e "reveries_inference_image_id=$REVERIES_INFERENCE_IMAGE_ID" \
  -e "reveries_inference_source_commit=$REVERIES_INFERENCE_SOURCE_COMMIT" --diff
```

Review the installed owner and rendered Compose model before acceptance:

```sh
sudo systemctl cat reveries_dev.service
sudo docker compose -f /srv/data/reveries_dev/docker-compose.yml config
sudo docker inspect reveries_dev-reveries-1 reveries_dev-inference-1
```

The gallery requires sign-in: `server.auth.rules` is `deny: all`, and the
users live in `/srv/data/reveries_dev/config/users.yml`, which the server owns
and rewrites from its admin page. The role writes that file only when it is
absent, with one admin named by `reveries_admin_username`, which defaults to `admin`.
The first apply needs the admin's salted hash; later applies leave the file
alone:

```sh
export REVERIES_ADMIN_HASH="$(node -e "pw=process.argv[1];const {createHash,randomBytes}=require('crypto');salt=randomBytes(12);hash=createHash('sha256').update(salt.toString()+pw).digest('base64');console.log('{SHA256-salted}'+salt.toString('base64')+'.'+hash)" '<password>')"
```

Add `-e "reveries_admin_password_hash=$REVERIES_ADMIN_HASH"` to both applies.
Google and Facebook sign-in appear when `reveries_google_client_id` and
`reveries_google_client_secret`, or the corresponding Facebook pair, are set.
They need an HTTPS `reveries_public_url`.
Register `https://gallery.example.com/auth/google/callback` or
`https://gallery.example.com/auth/facebook/callback` with the provider.

Run the live checks after both applies succeed:

```sh
export REVERIES_USER=admin REVERIES_PASSWORD='<password>'
make smoke REVERIES_URL=https://gallery.example.com/ EXPECT_ML=1
sudo systemctl restart reveries_dev.service
make smoke REVERIES_URL=https://gallery.example.com/ EXPECT_ML=1
```

Without credentials the gallery answers 401, also to a forged
`X-Forwarded-For: 127.0.0.1`:

```sh
curl -s -o /dev/null -w '%{http_code}\n' https://gallery.example.com/api/database.json
curl -s -o /dev/null -w '%{http_code}\n' -H 'X-Forwarded-For: 127.0.0.1' \
  https://gallery.example.com/api/database.json
```
