# Serving a shared snapshot

`goregraph team <published-root>` serves MCP over standard input and output.
An operator selects a trusted, immutable project or workspace. One SSH
connection starts one process. It resolves the release link once and accepts
only `task_context`, with no client-supplied root, expert tools or watcher
inspection. The normal local MCP command keeps its existing behavior.

## Publish from a trusted CI job

Use one Unix host with a private store such as `/srv/goregraph/orders`.
A single trusted publisher owns the store and its releases. Keep the release
tree separate from other GoreGraph workspaces. Use a protected branch and
serialize publication jobs. Never run this step on untrusted pull requests.

Build the following helper from the same trusted GoreGraph revision used to
prepare and serve the index.

```sh
go build -o /opt/goregraph/bin/publish-team ./scripts/publish-team
```

The example below runs **on the serving host**, in a trusted Git checkout.
Configure the absolute paths for that host. Give the reader account read and
directory traversal access to this store through operator-managed permissions,
including hidden lock files. Default private file modes may require ACLs.
Keep both the release and its parent directories unwritable by readers.
Only include source that all users of the endpoint are authorized to see.

```bash
set -euo pipefail
umask 077
store=/srv/goregraph/orders
revision=$(git rev-parse --verify HEAD)
release="$store/releases/$revision"
mkdir "$release"
git archive --format=tar "$revision" | tar -xf - -C "$release"
/opt/goregraph/bin/goregraph build agent "$release"
/opt/goregraph/bin/goregraph context "$release" --query "orders" >/dev/null
/opt/goregraph/bin/goregraph team "$release" </dev/null
/opt/goregraph/bin/publish-team "$store" "$revision"
```

Create the store and `releases` directory in advance. Use a fresh release ID
for each build. The context request initializes optional read locks at the
final path. Supply a representative query for your project. Verify access as
the dedicated reader before promotion. Source and index stay together since
the server checks out-of-date evidence against local files. A manifest alone
cannot establish that all inputs are current. Keep credentials, generated
outputs from older versions and unrelated repositories out of the checkout.

The helper validates the existing index, rejects a known stale or incomplete
manifest, then renames a temporary symlink over `current` atomically. A failed
validation leaves the previous selection active. To roll back, run the helper
with an older intact release ID. Keep old directories until their sessions
finish. Clients reconnect to pick up a new selection. No job is installed
automatically and no source is sent to a third party by this helper.

## Connect over OpenSSH

Use a dedicated account with no unrelated data access. The server relies on
the OS and SSH for isolation and authentication. The fixed path is not a
sandbox. Trust the publisher, configuration and source tree. Separate access
groups require separate stores and accounts. Use a restricted forced command
for each authorized key, following the [OpenSSH authorized keys documentation](https://man.openbsd.org/sshd.8#AUTHORIZED_KEYS_FILE_FORMAT).

```text
restrict,command="/opt/goregraph/bin/goregraph team /srv/goregraph/orders/current" ssh-ed25519 PUBLIC_KEY
```

With a verified host key and the appropriate identity configured in SSH, an
MCP client can launch the following stdio transport.

```json
{
  "mcpServers": {
    "orders-snapshot": {
      "command": "ssh",
      "args": ["-T", "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=yes", "orders-reader@your-host"]
    }
  }
}
```

Ask about the published revision and omit `root`. The client needs no local
checkout. Snapshot questions cannot see unpublished edits. Use local GoreGraph
for active development. Treat missing snapshot evidence as unknown unless
you can verify the exact same revision with authorized source access.
