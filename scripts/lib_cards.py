#!/usr/bin/env python3

# Cards the box has backed up before (data/cards.json).
#
# A card that comes back (the team goes on shooting on it) must not be copied again as a whole: its files that are already
# on the backup drive, in the folder of an earlier backup, are left out (rsync --compare-dest) and the check of the backup
# finds them there. Only what is new on the card is copied, into the folder of the event the files belong to.
#
# The card is known by the ID file the box writes on it (<id>.lbbid, LbbDeviceID) and by the UUID of its file system (the touch UI
# knows the UUID before the card is mounted). A card that was formatted in the camera has neither: it is a new card.

import json
import os
import subprocess
import time

MAX_FOLDERS = 18		# rsync takes at most 20 --compare-dest folders
FILE = os.path.join(os.path.dirname(os.path.abspath(__file__)), 'data', 'cards.json')


def load(path=FILE):
	try:
		with open(path) as f:
			data = json.load(f)
		return data if isinstance(data, dict) and isinstance(data.get('cards'), dict) else {'cards': {}}
	except (OSError, ValueError):
		return {'cards': {}}


def find(registry, lbbid='', uuid=''):
	# (key, entry) of the card, or (None, None)
	cards = registry.get('cards', {})
	if lbbid and lbbid in cards:
		return lbbid, cards[lbbid]
	if uuid:
		for key, entry in cards.items():
			if entry.get('uuid') == uuid:
				return key, entry
	return None, None


def filesystem_uuid(mount_point):
	# UUID of the file system mounted at mount_point ('' if it is not known)
	try:
		source = subprocess.check_output(['/usr/bin/findmnt', '-n', '-o', 'SOURCE', mount_point], stderr=subprocess.DEVNULL).decode().strip()
		return subprocess.check_output(['/usr/bin/lsblk', '-n', '-d', '-o', 'UUID', source], stderr=subprocess.DEVNULL).decode().strip()
	except Exception:
		return ''


def earlier_folders(entry, medium, target_root, current_folder):
	# the folders of earlier backups of this card on the same backup drive that are still there, newest first,
	# not the folder of this backup (absolute paths)
	if not entry:
		return []
	found = []
	for item in sorted(entry.get('folders', []), key=lambda x: x.get('time', 0), reverse=True):
		folder = str(item.get('folder', '')).strip('/')
		if not folder or item.get('medium') != medium or folder == str(current_folder).strip('/'):
			continue
		absolute = os.path.join(target_root, folder)
		if os.path.isdir(absolute) and absolute not in found:
			found.append(absolute)
	return found[:MAX_FOLDERS]


def record(lbbid, uuid, name, medium, folder, project=None, path=FILE):
	# the backup of this card went to folder (below the backup drive): remembered for the next time
	registry = load(path)
	key, entry = find(registry, lbbid, uuid)
	key = key or lbbid or uuid
	if not key:
		return
	entry = entry or {'folders': []}
	entry['uuid'] = uuid or entry.get('uuid', '')
	entry['name'] = name or entry.get('name', '')
	entry['last'] = int(time.time())
	if project:
		entry.update({k: project[k] for k in ('client', 'event', 'crew', 'card') if project.get(k)})
	folders = [item for item in entry.get('folders', []) if not (item.get('folder') == folder and item.get('medium') == medium)]
	folders.append({'folder': folder, 'medium': medium, 'time': int(time.time())})
	entry['folders'] = folders[-40:]
	registry['cards'][key] = entry
	os.makedirs(os.path.dirname(path), exist_ok=True)
	temporary = path + '.tmp'
	with open(temporary, 'w') as f:
		json.dump(registry, f, indent=1, ensure_ascii=False)
	os.chmod(temporary, 0o644)
	os.replace(temporary, path)
