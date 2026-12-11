# Greenhouse
A lightweight cache proxy designed to withstand DDoS. Useful for blogs, wikis, small news sites and other low budget content websites.

## Features
- **In-Memory Cache**: It doesn't require third-party dependencies like redis or memcached, unleashes the full speed of local memory accessing.
- **LFU Eviction**: The eviction mechanism implements time-decayed access frequency counting using [exponential moving average](https://en.wikipedia.org/wiki/Exponential_smoothing) to ensure recent hot pages stay in cache, and a botnet hitting ramdom URLs can't make much impact.
- **Hot Reload**: Works well with systemd because the process will respond to the standard reload signal `SIGHUP` and perform a hot reload of config file.
- **Multi-Host Routing**: You can configure it to cache multiple websites at once using a map of public URLs to internal URLs.
- **Cloudflare Turnstile Integration**: Protects uncached pages with [Turnstile](https://developers.cloudflare.com/turnstile/) verification, this is particularly useful against ramdom scans from bots and blocks some injection tools as well, since these tools usually test injection using invalid URL queries.

## Quick Start
Installation (Go 1.26+):
```sh
go install github.com/klinoklaz/greenhouse@latest
```

Run against a single upstream target:
```sh
greenhouse -t http://localhost:8080
```

Use a config file:
```sh
# This comes with detailed descriptions for every option
wget https://github.com/klinoklaz/greenhouse/blob/main/config.yaml
# Or generate a default one:
# greenhouse -g yaml > config.yaml
vim config.yaml
greenhouse -f config.yaml
```

To keep it running after logging out from ssh:
```sh
nohup greenhouse -f config.yaml &
```

Reload configuration (hot reload):
```sh
kill -HUP $(pgrep greenhouse)
```

## Example With Nginx
A standalone cache proxy setup has some limitations:

- Your contents may be updated at any time, but the cache won't change automatically.
- The proxy can't distinguish between pseudo-static contents (usually html, js, css) and static assets (jpg, zip), but caching static assets brings little performance boost while consuming large amounts of memory.

So you may prefer to use it along with other reverse proxy services to enable you to switch between cached and realtime content, or route some requests to filesystem. Below is an example setup with nginx:

```nginx
# Your real backend (some PHP CMS)
server {
    # Set rules.target to http://127.0.0.1:2323 in config.yaml
    listen 127.0.0.1:2323;
    root /var/www/html;
    location / {
        index index.php;
        try_files $uri $uri/ /index.php$is_args$args;
    }
    location ~ \.php {
        include fastcgi_params;
        fastcgi_pass unix:/var/run/php/php8.5-fpm.sock;
        fastcgi_index index.php;
        fastcgi_param SCRIPT_FILENAME $document_root/$fastcgi_script_name;
    }
}
# Caching proxy
server {
    listen 80;
    root /var/www/html;
    location / {
        index index.php;
        # Serve static assets from filesystem
        try_files $uri $uri/ /index.php$is_args$args;
    }
    location ~ \.php$ {
        # Set server.real_ip_header to X-Real-IP in config.yaml
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header Host $host;
        proxy_request_buffering off;
        proxy_redirect off;
        proxy_pass http://127.0.0.1:3456$request_uri;
    }
}
```