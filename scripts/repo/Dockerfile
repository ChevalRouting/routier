ARG ALPINE_IMAGE
FROM $ALPINE_IMAGE

RUN apk add --no-cache abuild openssl python3 tar

ENTRYPOINT ["python3", "/repo/repo.py"]
