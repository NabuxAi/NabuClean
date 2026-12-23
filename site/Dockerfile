# The website with its small service. Built from the root of the repository:
#   docker build -f site/Dockerfile -t nabuclean-site .

FROM node:24-alpine AS pages
WORKDIR /src/site
COPY site/package.json site/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY site ./
COPY ui/art /src/ui/art
COPY ui/src /src/ui/src
RUN node build.mjs

FROM golang:1.26-alpine AS service
WORKDIR /src
COPY go.mod go.sum ./
COPY internal/release internal/release
COPY site/*.go site/
# go test needs no built pages: it brings its own small ones
RUN CGO_ENABLED=0 go test ./internal/release ./site && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/site ./site
RUN mkdir -p /data

FROM gcr.io/distroless/static-debian12:nonroot
# A volume takes over the owner of the folder it is mounted on, and this image has no shell to change it later.
COPY --from=service --chown=65532:65532 /data /data
COPY --from=service /out/site /site
COPY --from=pages /src/site/dist /dist
ENV ADDR=:8080 DIST=/dist DATA=/data
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 CMD ["/site", "-health"]
ENTRYPOINT ["/site"]
