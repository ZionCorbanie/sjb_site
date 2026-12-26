#!/bin/sh
set -eu

cd "$(dirname "$0")/../.."

mkdir -p static/script static/css static/css/images

cp node_modules/htmx.org/dist/htmx.min.js static/script/htmx.min.js
cp node_modules/htmx-ext-response-targets/dist/response-targets.min.js static/script/response-targets.min.js
cp node_modules/sweetalert2/dist/sweetalert2.min.js static/script/sweetalert2.min.js
cp node_modules/sweetalert2/dist/sweetalert2.min.css static/css/sweetalert2.min.css
cp node_modules/quill/dist/quill.js static/script/quill.js
cp node_modules/quill-image-uploader/dist/quill.imageUploader.min.js static/script/quill.imageUploader.min.js
cp node_modules/leaflet/dist/leaflet.js static/script/leaflet.js
cp node_modules/leaflet/dist/leaflet.css static/css/leaflet.css
cp node_modules/leaflet/dist/images/* static/css/images/
