# Reveries development deployment

This playbook manages the existing `reveries_dev.service` Compose owner at
`/srv/data/reveries_dev`. It does not manage the public prefix-stripping proxy.

The role preserves the existing photo source, credits, index, database, events,
and storage paths. Collections and tags remain in `events.db`. The role refuses
to continue if the durable files or the 176-photo source library are absent.

The role starts two host-network services. The container proxy reaches
Reveries on host port `49179`, bound to `0.0.0.0`. One inference container
binds `127.0.0.1:49180` and serves the embeddings sub-app at `/embeddings` and
the vision sub-app at `/vision`. The server imports sources on start and
watches for changes, so both sub-apps must stay online: `INFERENCE_APPS`
(`reveries_inference_apps`) keeps its default `embeddings,vision`. The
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

Run the S23b live gates only after both applies succeed:

```sh
make smoke REVERIES_URL=https://krons.cx/reveries/ EXPECT_ML=1
sudo systemctl restart reveries_dev.service
make smoke REVERIES_URL=https://krons.cx/reveries/ EXPECT_ML=1
```
