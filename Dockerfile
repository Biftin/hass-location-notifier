FROM python:3.14-alpine

ENV LANG C.UTF-8

# Install requirements for run.sh
RUN apk add --no-cache jq bash

WORKDIR /app

# Copy project files
COPY pyproject.toml .
COPY *.py .
COPY run.sh .

# Install dependencies
RUN pip install .

# Fix permissions
RUN chmod +x run.sh

CMD [ "/app/run.sh" ]
