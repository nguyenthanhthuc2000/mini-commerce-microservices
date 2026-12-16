FROM composer:2 AS vendor
WORKDIR /app
COPY composer.json composer.lock ./
# The final image provides the extensions; scripts need the application code
RUN composer install --no-dev --no-scripts --no-autoloader --no-interaction --prefer-dist --ignore-platform-req=ext-*
COPY . .
RUN composer dump-autoload --no-dev --no-scripts --optimize --classmap-authoritative \
 && rm -f bootstrap/cache/*.php

FROM serversideup/php:8.3-fpm-nginx-alpine
ENV NGINX_HTTP_PORT=8000 \
    NGINX_CLIENT_MAX_BODY_SIZE=1M \
    HEALTHCHECK_PATH=/ready \
    PHP_OPCACHE_ENABLE=1 \
    PHP_FPM_PM_CONTROL=static \
    PHP_FPM_PM_MAX_CHILDREN=20
USER root
COPY --chmod=755 docker/90-prepare.sh /etc/entrypoint.d/90-prepare.sh
USER www-data
COPY --from=vendor --chown=www-data:www-data /app /var/www/html
EXPOSE 8000
