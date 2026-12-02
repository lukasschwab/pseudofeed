# pseudofeed

Roughly emulate "send-to-Feedbin" behavior for use with other readers, e.g. Miniflux.

+ Send pages to it at `/`.
+ Get those pages in a JSON feed at `/feed.json`.

## Share from Android

1. Open pseudofeed's index in Chrome on Android over trusted HTTPS. For a
   private instance, connect to your tailnet and use its Tailscale Serve HTTPS address.
2. From Chrome's menu, choose **Install app** (sometimes under **Add to Home
   screen**). Install the app, not just a shortcut.
3. Share an article from your browser or reader and select **pseudofeed**.
   The feed opens after the link is saved. Your phone must be able to reach
   the instance when sharing; there is no offline queue.

No separate Android app is required. Existing clients can still send JSON
(`{"url":"https://example.org/article"}`) to `POST /`.
