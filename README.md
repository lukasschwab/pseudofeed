# pseudofeed

Roughly emulate "send-to-Feedbin" behavior for use with other readers, e.g. Miniflux.

+ Send pages to it at `/`.
+ Get those pages in a JSON feed at `/feed.json`.
+ Inspect the running server's build metadata at `GET /version`, or run
  `pseudofeed --version` without starting the server.

Successful pushes to `main` produce a `pseudofeed.linux-arm64@<short-sha>`
artifact in GitHub Actions. Its version JSON includes the full Git revision.
