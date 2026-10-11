# Reveries development deployment

This playbook manages the existing `reveries_dev.service` Compose owner at
`/srv/data/reveries_dev`. It does not manage the public prefix-stripping proxy.

The role preserves the existing photo source, credits, index, database, events,
and storage paths. Collections and tags remain in `events.db`. The role refuses
to continue if the durable files or the 176-photo source library are absent.

The role starts three host-network services. Reveries binds to
`127.0.0.1:49179`. Embeddings bind to `127.0.0.1:49180`. Vision binds to
`127.0.0.1:49181`. The server imports sources on start and watches for changes,
so vision must remain online with embeddings.

The inference image is pinned to
`reveries-inference:verify-7f28e4a`, image ID
`sha256:663e954f4dc17e251a48b1b76ee52e5b4e5a814bdbef25f8a01dc559decaa87c`,
and source `7f28e4a4c6bc7daf4dae22a3d4a7790cf7bd07af`. The role verifies all three
values before it changes a file.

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
```

Apply the same reviewed values twice. The second recap must report
`changed=0`:

```sh
sudo ansible-playbook -i localhost, -c local deploy/ansible/reveries.yml \
  -e "reveries_image_id=$REVERIES_IMAGE_ID" \
  -e "reveries_source_commit=$REVERIES_SOURCE_COMMIT" --diff
sudo ansible-playbook -i localhost, -c local deploy/ansible/reveries.yml \
  -e "reveries_image_id=$REVERIES_IMAGE_ID" \
  -e "reveries_source_commit=$REVERIES_SOURCE_COMMIT" --diff
```

Review the installed owner and rendered Compose model before acceptance:

```sh
sudo systemctl cat reveries_dev.service
sudo docker compose -f /srv/data/reveries_dev/docker-compose.yml config
sudo docker inspect reveries_dev-reveries-1 \
  reveries_dev-inference-embeddings-1 reveries_dev-inference-vision-1
```

Run the S23b live gates only after both applies succeed:

```sh
make smoke REVERIES_URL=https://krons.cx/reveries/ EXPECT_ML=1
sudo systemctl restart reveries_dev.service
make smoke REVERIES_URL=https://krons.cx/reveries/ EXPECT_ML=1
```
