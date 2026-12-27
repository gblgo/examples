FROM scratch
ARG SERVICE
WORKDIR /app
COPY --chmod=0555 bin/${SERVICE} /app/service
COPY --chmod=0555 bin/check /app/check
COPY --chmod=0444 config/${SERVICE}.yaml /app/application.yaml
USER 65532:65532
ENV GBL_SERVER_PORT=8080
EXPOSE 8080
STOPSIGNAL SIGTERM
HEALTHCHECK --interval=5s --timeout=3s --start-period=10s --retries=3 CMD ["/app/check"]
ENTRYPOINT ["/app/service"]
