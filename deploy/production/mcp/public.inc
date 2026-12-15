location = /mcp {
    if ($scheme != https) { return 403; }
    if ($host != quantlab.wang) { return 403; }
    access_log off;
    error_log /dev/null;
    add_header Cache-Control "private, no-store" always;
    add_header X-Frame-Options DENY always;
    add_header Referrer-Policy no-referrer always;
    add_header Strict-Transport-Security "max-age=31536000" always;
    add_header Vary Accept always;
    error_page 418 = @mcp_html;
    set $browser "$request_method:$http_accept";
    if ($browser ~* "^GET:.*text/html") { return 418; }
    proxy_pass http://127.0.0.1:8190;
    proxy_set_header Host $proxy_host;
    proxy_set_header X-Forwarded-Proto https;
    proxy_set_header X-Forwarded-For $remote_addr;
    proxy_set_header X-User-Id "";
    proxy_http_version 1.1;
    proxy_set_header Connection "";
    proxy_cache off;
    proxy_buffering off;
    proxy_read_timeout 180s;
}
location ^~ /mcp/ {
    access_log off;
    error_log /dev/null;
    add_header Cache-Control "private, no-store" always;
    add_header X-Frame-Options DENY always;
    add_header Referrer-Policy no-referrer always;
    add_header Strict-Transport-Security "max-age=31536000" always;
    try_files /index.html =404;
}
location ^~ /oauth/ {
    access_log off;
    error_log /dev/null;
    add_header Cache-Control "private, no-store" always;
    add_header X-Frame-Options DENY always;
    add_header Referrer-Policy no-referrer always;
    add_header Strict-Transport-Security "max-age=31536000" always;
    proxy_pass http://127.0.0.1:8190;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-Proto https;
    proxy_set_header X-Forwarded-For $remote_addr;
    proxy_set_header X-User-Id "";
    proxy_http_version 1.1;
    proxy_set_header Connection "";
    proxy_cache off;
    proxy_buffering off;
    proxy_read_timeout 180s;
}
location = /.well-known/oauth-authorization-server {
    access_log off;
    error_log /dev/null;
    add_header Cache-Control "private, no-store" always;
    add_header X-Frame-Options DENY always;
    add_header Referrer-Policy no-referrer always;
    add_header Strict-Transport-Security "max-age=31536000" always;
    proxy_pass http://127.0.0.1:8190;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-Proto https;
    proxy_set_header X-Forwarded-For $remote_addr;
    proxy_set_header X-User-Id "";
    proxy_http_version 1.1;
    proxy_set_header Connection "";
    proxy_cache off;
    proxy_buffering off;
    proxy_read_timeout 180s;
}
location = /.well-known/oauth-protected-resource/mcp {
    access_log off;
    error_log /dev/null;
    add_header Cache-Control "private, no-store" always;
    add_header X-Frame-Options DENY always;
    add_header Referrer-Policy no-referrer always;
    add_header Strict-Transport-Security "max-age=31536000" always;
    proxy_pass http://127.0.0.1:8190;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-Proto https;
    proxy_set_header X-Forwarded-For $remote_addr;
    proxy_set_header X-User-Id "";
    proxy_http_version 1.1;
    proxy_set_header Connection "";
    proxy_cache off;
    proxy_buffering off;
    proxy_read_timeout 180s;
}
location ^~ /api/v1/mcp/ {
    access_log off;
    error_log /dev/null;
    add_header Cache-Control "private, no-store" always;
    add_header X-Frame-Options DENY always;
    add_header Referrer-Policy no-referrer always;
    add_header Strict-Transport-Security "max-age=31536000" always;
    proxy_pass http://127.0.0.1:8000;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-Proto https;
    proxy_set_header X-Forwarded-For $remote_addr;
    proxy_set_header X-User-Id "";
    proxy_http_version 1.1;
    proxy_set_header Connection "";
    proxy_cache off;
    proxy_buffering off;
    proxy_read_timeout 180s;
}
location @mcp_html {
    access_log off;
    error_log /dev/null;
    add_header Cache-Control "private, no-store" always;
    add_header X-Frame-Options DENY always;
    add_header Referrer-Policy no-referrer always;
    add_header Strict-Transport-Security "max-age=31536000" always;
    add_header Vary Accept always;
    try_files /index.html =404;
}
