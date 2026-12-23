# The website as seen from Iran: everything heavy is kept here, so downloads run at local speed.
FROM nginx:1.27-alpine
RUN rm -f /etc/nginx/conf.d/default.conf
COPY default.conf.template /etc/nginx/templates/default.conf.template
