# The speaker embedding service. Build in this directory:
#
#   docker build -t aiiot-voiceprint .
#
# The model is downloaded into the image and checked against its pinned SHA-256.
# The libraries need glibc, so neither stage can be Alpine.
FROM golang:1.27-bookworm@sha256:d545147393d9f53226bb60624f0f53a6173493c9d3eb456ec800e15b9152036e AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go download-model.sh ./
RUN ./download-model.sh /out/model.onnx
RUN CGO_ENABLED=1 go build -trimpath -ldflags '-s -w' -o /out/voiceprint .
# The libraries of this architecture, from the modules that carry them.
RUN set -eu; \
    case "$(go env GOARCH)" in amd64) triple=x86_64-unknown-linux-gnu ;; arm64) triple=aarch64-unknown-linux-gnu ;; \
    *) echo "unsupported architecture" >&2; exit 1 ;; esac; \
    dir="$(go list -m -f '{{.Dir}}' github.com/k2-fsa/sherpa-onnx-go-linux/v2)/lib/$triple"; \
    mkdir /out/lib; cp "$dir/libsherpa-onnx-c-api.so" "$dir/libonnxruntime.so" /out/lib/

FROM debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c
COPY --from=build /out/lib/ /usr/local/lib/
RUN ldconfig
COPY --from=build /out/voiceprint /usr/local/bin/voiceprint
COPY --from=build /out/model.onnx /models/model.onnx
COPY APACHE-2.0.txt NOTICE /usr/share/doc/voiceprint/
USER 65532:65532
ENV VOICEPRINT_MODEL=/models/model.onnx VOICEPRINT_LISTEN=0.0.0.0:8100
EXPOSE 8100
HEALTHCHECK --interval=30s --timeout=5s CMD ["voiceprint", "-health"]
ENTRYPOINT ["voiceprint"]
