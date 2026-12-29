# Two images. The last one, used by default, holds nothing but Harmattan and runs as an ordinary user.
FROM golang:1.26-bookworm@sha256:d82c8c8dab5c865232fec0667bc1d1e7796800739ec1cac0c9ba88dd744adeb0 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY *.go ./
COPY api api
COPY cmd cmd
COPY deploy deploy
COPY docs docs
COPY internal internal
COPY packs packs
ARG VERSION=1.0.0-dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=$VERSION" -o /harmattan ./cmd/harmattan && mkdir /data

# For GitLab and Jenkins, which run a job's commands in a shell inside the image: docker build --target ci
FROM alpine:3.25@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e AS ci
COPY --from=build /harmattan /usr/local/bin/harmattan
COPY LICENSE NOTICE THIRD_PARTY_NOTICES.txt /licenses/
CMD ["harmattan", "help"]

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /harmattan /harmattan
COPY --from=build --chown=65532:65532 /data /data
COPY LICENSE NOTICE THIRD_PARTY_NOTICES.txt /licenses/
LABEL org.opencontainers.image.title="Harmattan" \
      org.opencontainers.image.description="FHIR testing, built for Nigeria" \
      org.opencontainers.image.source="https://github.com/ikechukwuifeanyi/harmattan" \
      org.opencontainers.image.licenses="Apache-2.0" \
      io.modelcontextprotocol.server.name="io.github.ikechukwuifeanyi/harmattan"
USER 65532:65532
EXPOSE 4880 4890
ENTRYPOINT ["/harmattan"]
CMD ["serve", "--in-container"]
