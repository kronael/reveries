# Reveries development deployment

This playbook manages the existing `reveries_dev.service` Compose owner at
`/srv/data/reveries_dev`. It does not manage the two proxies in front of it:
hel1's nginx passes `/v5/` to the hel1v5 VM, and the azrael `nginx` role on
hel1v5 passes `/` to port `49179` with Host `127.0.0.1`, so every public name
passes the Host check. `reveries_public_url` is the public address.

The role preserves the existing photo source, credits, index, database, events,
and storage paths. Collections and tags remain in `events.db`. The role refuses
to continue if the durable files or the 176-photo source library are absent.

The role starts two host-network services. The container proxy reaches
Reveries on host port `49179`, bound to `0.0.0.0`. One inference container
binds `127.0.0.1:49180` and serves the embeddings sub-app at `/embeddings` and
the vision sub-app at `/vision`. The server imports sources on start and
watches for changes, so both sub-apps must stay online: the app default
`INFERENCE_APPS=embeddings,vision` applies. The
container is limited to 3 GiB (`reveries_inference_memory`).

Both images require their full immutable IDs and the same source commit.
The role verifies the IDs, source labels, and entrypoints before it changes a file.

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
  -e "reveries_image_id=$REVERIES_IMAGE_ID" \
  -e "reveries_source_commit=$REVERIES_SOURCE_COMMIT" \
  -e "reveries_inference_image_id=$REVERIES_INFERENCE_IMAGE_ID" \
  -e "reveries_inference_source_commit=$REVERIES_INFERENCE_SOURCE_COMMIT" --diff
sudo ansible-playbook -i localhost, -c local deploy/ansible/reveries.yml \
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
absent, with one admin named by `reveries_admin_username` (default `admin`).
The first apply needs the admin's salted hash; later applies leave the file
alone:

```sh
export REVERIES_ADMIN_HASH="$(node -e "pw=process.argv[1];const {createHash,randomBytes}=require('crypto');salt=randomBytes(12);hash=createHash('sha256').update(salt.toString()+pw).digest('base64');console.log('{SHA256-salted}'+salt.toString('base64')+'.'+hash)" '<password>')"
```

Add `-e "reveries_admin_password_hash=$REVERIES_ADMIN_HASH"` to both applies.
Google and Facebook sign-in appear when `reveries_google_client_id` and
`reveries_google_client_secret` (or the `facebook` pair) are set. They need an
https `reveries_public_url`; register `<publicUrl>auth/<provider>/callback`
with the provider.

Run the S23b live gates only after both applies succeed:

```sh
export REVERIES_USER=admin REVERIES_PASSWORD='<password>'
make smoke REVERIES_URL=http://hel1.quantblue.tech/v5/ EXPECT_ML=1
sudo systemctl restart reveries_dev.service
make smoke REVERIES_URL=http://hel1.quantblue.tech/v5/ EXPECT_ML=1
```

Without credentials the gallery answers 401, also to a forged
`X-Forwarded-For: 127.0.0.1`:

```sh
curl -s -o /dev/null -w '%{http_code}\n' http://hel1.quantblue.tech/v5/api/database.json
curl -s -o /dev/null -w '%{http_code}\n' -H 'X-Forwarded-For: 127.0.0.1' \
  http://hel1.quantblue.tech/v5/api/database.json
```
