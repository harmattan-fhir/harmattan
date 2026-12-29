# The released images hold the same programs as the release's archives: docker build -f deploy/release.Dockerfile dist
FROM --platform=$BUILDPLATFORM alpine:3.25@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e AS files
ARG VERSION TARGETARCH
ADD harmattan_${VERSION}_linux_${TARGETARCH}.tar.gz /out/
RUN mkdir /data

FROM alpine:3.25@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e AS ci
COPY --from=files /out/harmattan /usr/local/bin/harmattan
COPY --from=files /out/LICENSE /out/NOTICE /out/THIRD_PARTY_NOTICES.txt /licenses/
CMD ["harmattan", "help"]

FROM scratch
COPY --from=files /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=files /out/harmattan /harmattan
COPY --from=files --chown=65532:65532 /data /data
COPY --from=files /out/LICENSE /out/NOTICE /out/THIRD_PARTY_NOTICES.txt /licenses/
LABEL org.opencontainers.image.title="Harmattan" \
      org.opencontainers.image.description="FHIR testing, built for Nigeria" \
      org.opencontainers.image.source="https://github.com/ikechukwuifeanyi/harmattan" \
      org.opencontainers.image.licenses="Apache-2.0" \
      io.modelcontextprotocol.server.name="io.github.ikechukwuifeanyi/harmattan"
USER 65532:65532
EXPOSE 4880 4890
ENTRYPOINT ["/harmattan"]
CMD ["serve", "--in-container"]
