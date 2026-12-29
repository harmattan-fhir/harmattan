# Two images. The last one, used by default, holds nothing but Harmattan and runs as an ordinary user.
FROM golang:1.27-bookworm@sha256:d545147393d9f53226bb60624f0f53a6173493c9d3eb456ec800e15b9152036e AS build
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
FROM alpine:3.22@sha256:49340b346798875b5592e5d420241f2f9cfba5f47e62ebb1446a1b34734e898f AS ci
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
      org.opencontainers.image.source="https://github.com/harmattan-fhir/harmattan" \
      org.opencontainers.image.licenses="Apache-2.0" \
      io.modelcontextprotocol.server.name="io.github.harmattan-fhir/harmattan"
USER 65532:65532
EXPOSE 4880 4890
ENTRYPOINT ["/harmattan"]
CMD ["serve", "--in-container"]
