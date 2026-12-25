FROM python:3.12-alpine
RUN apk add --no-cache postgresql-client
WORKDIR /app
COPY board.py monitor.py service.py ./
USER 65534:65534
ENTRYPOINT ["python","-B","service.py"]
