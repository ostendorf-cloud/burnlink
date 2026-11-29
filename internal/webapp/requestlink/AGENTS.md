# internal/webapp/requestlink

`internal/webapp/requestlink` answers the request link's own endpoints: create a link, read its
limits (`GET`, for the submit page), submit a sealed payload to it, and open everything waiting
for the owner. Each draws from a rate limiter keyed by the resolved client address, per link
for all but create. `MaxConcurrentSubmissions` caps submissions held at once, not a lifetime
total: an open call frees every slot. Written against
`internal/store.Store`, not against `memstore` directly, so swapping in the real client changes
no call site here.
