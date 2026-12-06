#!/usr/bin/env bash
# Builds the wallpapers in home/dot_local/share/wallpapers: for workspaces
# 1-4 a landscape and a function each.
# Needs go, curl and ImageMagick (magick).
#
# Landscapes: EOxCloudless 2016 by EOX IT Services GmbH (Contains modified
# Copernicus Sentinel data 2016), CC BY 4.0, https://cloudless.eox.at
# Downloads go to the cache and are never overwritten: delete one by hand
# to fetch it again. The JPEGs in the repo are replaced on every build.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
out="$here/../../home/dot_local/share/wallpapers"
cache="${XDG_CACHE_HOME:-$HOME/.cache}/wallpapers"

mkdir -p "$cache"
go -C "$here" build -o "$cache/wallpapers" .

# A 16:9 area centered on a point, width in km, as the WMS wants it:
# lon_min,lat_min,lon_max,lat_max
bbox() {
    awk -v lat="$1" -v lon="$2" -v km="$3" 'BEGIN {
        pi = atan2(0, -1)
        half_lon = km / (111.32 * cos(lat * pi / 180)) / 2
        half_lat = km * 1440 / 2560 / 111.32 / 2
        printf "%.4f,%.4f,%.4f,%.4f", lon - half_lon, lat - half_lat, lon + half_lon, lat + half_lat
    }'
}

# fetch <name> <lat> <lon> <width_km>: one cloud-free satellite picture
fetch() {
    local file="$cache/$1.jpg"
    if [ -e "$file" ]; then
        echo "c'è già: $file"
        return
    fi
    local url="https://tiles.maps.eox.at/wms?service=WMS&request=GetMap&version=1.1.1"
    url="$url&layers=s2cloudless&srs=EPSG:4326&format=image/jpeg"
    url="$url&width=2560&height=1440&bbox=$(bbox "$2" "$3" "$4")"
    curl --silent --fail --proto '=https' --output "$file" "$url"
}

# jpeg <in.png> <out.jpg>: a tenth of the PNG size, same look
jpeg() {
    magick "$1" -quality 90 "$2"
}

fetch rovereto 45.8906 11.0400 25
fetch ziano    46.2856 11.5650 25
fetch elba     42.7800 10.2500 45
fetch follonica 42.9264 10.7614 30

bin="$cache/wallpapers"

"$bin" recolor "$cache/rovereto.jpg"  "$cache/1-landscape.png" 0.7
"$bin" recolor "$cache/ziano.jpg"     "$cache/2-landscape.png" 0.7
"$bin" recolor "$cache/elba.jpg"      "$cache/3-landscape.png" 0.7
"$bin" recolor "$cache/follonica.jpg" "$cache/4-landscape.png" 0.7

"$bin" function mandelbrot   red,orange_b,yellow_b "$cache/1-function.png"
"$bin" function clifford     purple,red_b,orange_b "$cache/2-function.png"
"$bin" function lorenz       blue,aqua_b,fg0       "$cache/3-function.png"
"$bin" function harmonograph aqua,blue_b,purple_b  "$cache/4-function.png"

jpeg "$cache/1-landscape.png" "$out/1-landscape.jpg"
jpeg "$cache/2-landscape.png" "$out/2-landscape.jpg"
jpeg "$cache/3-landscape.png" "$out/3-landscape.jpg"
jpeg "$cache/4-landscape.png" "$out/4-landscape.jpg"

jpeg "$cache/1-function.png" "$out/1-function.jpg"
jpeg "$cache/2-function.png" "$out/2-function.jpg"
jpeg "$cache/3-function.png" "$out/3-function.jpg"
jpeg "$cache/4-function.png" "$out/4-function.jpg"

echo "fatto: $out"
