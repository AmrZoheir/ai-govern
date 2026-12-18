FROM python:3.12-slim
WORKDIR /app
COPY requirements-security.txt ./
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt
COPY aigovern_eval ./aigovern_eval
EXPOSE 8000
CMD ["uvicorn", "aigovern_eval.service:app", "--host", "0.0.0.0", "--port", "8000"]
