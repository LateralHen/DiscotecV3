import requests
import os
import json
from dotenv import load_dotenv

load_dotenv()

# barcode = input("Inserisci il codice a barre: ").strip()
barcode = "74731337187"
key = os.getenv("DISCOGS_KEY")

headers = {
    "User-Agent": "DiscogsColl/1.0"
}

search_url = "https://api.discogs.com/database/search"

params = {
    "barcode": barcode,
    "key": key
}

search_response = requests.get(search_url, params=params, headers=headers)
search_data = search_response.json()

results = search_data.get("results", [])

if not results:
    print("Nessun risultato trovato")
    exit()

release_id = results[0]["id"]

release_url = f"https://api.discogs.com/releases/{release_id}"

release_response = requests.get(release_url, headers=headers)
release_data = release_response.json()

print("\n===== RELEASE INFO =====\n")

print("Titolo:", release_data.get("title"))
print("Anno:", release_data.get("year"))
print("Paese:", release_data.get("country"))

artists = ", ".join(a["name"] for a in release_data.get("artists", []))
print("Artista:", artists)

labels = ", ".join(l["name"] for l in release_data.get("labels", []))
print("Label:", labels)

genres = ", ".join(release_data.get("genres", []))
print("Generi:", genres)

styles = ", ".join(release_data.get("styles", []))
print("Stili:", styles)

formats = ", ".join(f["name"] for f in release_data.get("formats", []))
print("Formato:", formats)

print("\n===== TRACKLIST =====")

for track in release_data.get("tracklist", []):

    # se ha sub_tracks
    if track.get("sub_tracks"):
        print(f"\n{track['title']}")

        for sub in track["sub_tracks"]:
            pos = sub.get("position", "")
            title = sub.get("title", "")
            duration = sub.get("duration", "N/A")

            print(f"{pos} - {title} ({duration})")

    else:
        pos = track.get("position", "")
        title = track.get("title", "")
        duration = track.get("duration", "N/A")

        print(f"{pos} - {title} ({duration})")

print("\n===== VIDEO =====")

for video in release_data.get("videos", []):
    print(video["title"])
    print(video["uri"])
    print()

print("===== NOTE =====\n")
print(release_data.get("notes", "N/A"))