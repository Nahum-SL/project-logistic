# Nuevo ticket para no mezclar el estado:

```bash
printf '%%PDF-1.4 orig %s\n' "$(date +%s)" > /tmp/a.pdf
SHA=$(sha256sum /tmp/a.pdf | cut -d' ' -f1); SIZE=$(stat -c %s /tmp/a.pdf)
T=$(curl -sS -X POST "$API/documents/uploads" -H 'Content-Type: application/json' \
  -d "{\"mime_type\":\"application/pdf\",\"file_size_bytes\":$SIZE,\"checksum_sha256\":\"$SHA\"}")
URL=$(jq -r .upload_url <<<"$T"); CS=$(jq -r '.headers["X-Amz-Checksum-Sha256"]' <<<"$T")

# A) mismo tamaño, contenido distinto, con el checksum firmado del original
head -c "$SIZE" /dev/urandom > /tmp/b.bin
curl -sS -w '\nA) HTTP %{http_code}\n' -X PUT -H 'Content-Type: application/pdf' \
  -H "X-Amz-Checksum-Sha256: $CS" --data-binary @/tmp/b.bin "$URL"

# B) mismo contenido, otro Content-Type (firmado como application/pdf)
curl -sS -w '\nB) HTTP %{http_code}\n' -X PUT -H 'Content-Type: text/html' \
  -H "X-Amz-Checksum-Sha256: $CS" --data-binary @/tmp/a.pdf "$URL"

# Qué quedó guardado
aws --endpoint-url http://localhost:4566 s3api head-object \
  --bucket project-logistic-documents-local --key "$(jq -r .storage_key <<<"$T")" \
  --checksum-mode ENABLED --query '{len:ContentLength,type:ContentType,sha:ChecksumSHA256}'
```

**importante**
En AWS real, ambos dan 403/400 (BadDigest y SignatureDoesNotMatch). Si Floci responde 200 en alguno, anótalo en docs/: es una diferencia con AWS y la verificación del backend con HeadObject es lo que te protege.

### RESULTADOS
A = HTTP 400
B = HTTP 200 <-Esto quiere decir que hay una diferencia con AWS real>