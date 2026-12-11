<?php
/*
# Author: Stefan Saam, github@saams.de

#######################################################################
# This program is free software: you can redistribute it and/or modify
# it under the terms of the GNU General Public License as published by
# the Free Software Foundation, either version 3 of the License, or
# (at your option) any later version.

# This program is distributed in the hope that it will be useful,
# but WITHOUT ANY WARRANTY; without even the implied warranty of
# MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
# GNU General Public License for more details.

# You should have received a copy of the GNU General Public License
# along with this program.  If not, see <http://www.gnu.org/licenses/>.
#######################################################################*/

// JSON backend of the touchscreen UI (touch.php).
// GET  ?action=status|services|recent|log|sysinfo|wifi
// POST action=backup|stop|function|power|mount|umount|wifi_connect|wifi_forget|comitup_set|set_after|idle_off  (header X-LBB-Touch required)

	// included subs print html (doctype, comments), keep it out of the json
	ob_start();

	$WORKING_DIR	= dirname(__FILE__);
	$config			= parse_ini_file($WORKING_DIR . "/config.cfg", false);
	$constants		= parse_ini_file($WORKING_DIR . "/constants.sh", false);

	include("sub-i18n-loader.php");
	include_once("sub-touch-services.php");
	include_once("sub-dashboard.php");

	function touch_respond($data, $status = 200) {
		while (ob_get_level()) {
			ob_end_clean();
		}
		http_response_code($status);
		header('Content-Type: application/json; charset=utf-8');
		header('Cache-Control: no-store');
		echo json_encode($data, JSON_UNESCAPED_UNICODE | JSON_UNESCAPED_SLASHES | JSON_INVALID_UTF8_SUBSTITUTE);
		exit();
	}

	function touch_fail($message, $status = 400) {
		touch_respond(array('ok' => false, 'error' => $message), $status);
	}

	# ---------- projects: client / crew / card ----------
	# A backup can go to <client>/<crew>/<card> on the backup drive. The names are saved on the box (data/projects.json),
	# so that they are offered again; the folders of the drive are listed too.

	function touch_project_name($value) {
		# a folder name: letters, numbers, spaces and - _ ( ) & . , ' ; never a path, never hidden; null if nothing is left
		$value	= preg_replace('/[^\p{L}\p{N} _().&,\'-]+/u', ' ', (string)$value);
		$value	= trim(preg_replace('/\s+/u', ' ', $value), " .\t");
		$value	= mb_substr($value, 0, 60);
		$value	= trim($value, " .");
		return($value === '' ? null : $value);
	}

	function touch_projects_file() {
		global $WORKING_DIR;
		return($WORKING_DIR . '/data/projects.json');
	}

	function touch_projects_load() {
		$data	= @json_decode((string)@file_get_contents(touch_projects_file()), true);
		$data	= is_array($data) ? $data : array();
		$data['clients']	= isset($data['clients']) && is_array($data['clients']) ? $data['clients'] : array();
		$data['crews']		= isset($data['crews']) && is_array($data['crews']) ? array_values($data['crews']) : array();
		return($data);
	}

	function touch_projects_save($data) {
		$file	= touch_projects_file();
		@mkdir(dirname($file), 0775, true);
		return(@file_put_contents($file, json_encode($data, JSON_PRETTY_PRINT | JSON_UNESCAPED_UNICODE), LOCK_EX) !== false);
	}

	function touch_projects_add($client, $event = null, $crew = null, $card = null) {
		# remembers a client, its event, the crew and the card (newest first)
		$data	= touch_projects_load();
		$entry	= isset($data['clients'][$client]) && is_array($data['clients'][$client]) ? $data['clients'][$client] : array();
		$entry['used']		= time();
		$entry['events']	= isset($entry['events']) && is_array($entry['events']) ? $entry['events'] : array();
		if ($event !== null) {
			$eventEntry	= isset($entry['events'][$event]) && is_array($entry['events'][$event]) ? $entry['events'][$event] : array();
			$eventEntry['used']		= time();
			$eventEntry['crews']	= isset($eventEntry['crews']) && is_array($eventEntry['crews']) ? $eventEntry['crews'] : array();
			if ($crew !== null) {
				$crewEntry	= isset($eventEntry['crews'][$crew]) && is_array($eventEntry['crews'][$crew]) ? $eventEntry['crews'][$crew] : array();
				$crewEntry['used']	= time();
				$crewEntry['cards']	= isset($crewEntry['cards']) && is_array($crewEntry['cards']) ? $crewEntry['cards'] : array();
				if ($card !== null and !in_array($card, $crewEntry['cards'], true)) {
					$crewEntry['cards'][]	= $card;
				}
				$eventEntry['crews'][$crew]	= $crewEntry;
				$data['crews']	= array_values(array_unique(array_merge(array($crew), $data['crews'])));
				$data['crews']	= array_slice($data['crews'], 0, 100);
			}
			$entry['events'][$event]	= $eventEntry;
		}
		$data['clients'][$client]	= $entry;
		if ($card !== null and $crew !== null and $event !== null) {
			global $WORKING_DIR;
			@file_put_contents($WORKING_DIR . '/data/last-project.json', json_encode(array('client' => $client, 'event' => $event, 'crew' => $crew, 'card' => $card, 'time' => time()), JSON_UNESCAPED_UNICODE), LOCK_EX);
		}
		return(touch_projects_save($data));
	}

	# ---------- second copy: the backup is copied to another drive and checked ----------

	function touch_mirror_config() {
		global $WORKING_DIR;
		$config	= @json_decode((string)@file_get_contents($WORKING_DIR . '/data/mirror.json'), true);
		return(is_array($config) ? array('id' => (string)($config['id'] ?? ''), 'name' => (string)($config['name'] ?? ''), 'auto' => !empty($config['auto'])) : array('id' => '', 'name' => '', 'auto' => false));
	}

	function touch_mirror_candidates($constants) {
		# the attached drives that can take a second copy: not the backup drive, not a card that is being backed up
		$choice		= touch_target_choice($constants);
		$drives		= array();
		foreach (touch_attached_drives() as $drive) {
			if (!touch_drive_openable($constants, $drive) and touch_drive_role($constants, $drive) !== 'browse') {
				continue;
			}
			if ($choice and $choice['id'] === ($drive['uuid'] ?: $drive['path'])) {
				continue;
			}
			$drives[]	= $drive;
		}
		return($drives);
	}

	function touch_mirror_drive($constants) {
		$config	= touch_mirror_config();
		if ($config['id'] === '') {
			return(null);
		}
		foreach (touch_mirror_candidates($constants) as $drive) {
			if (($drive['uuid'] ?: $drive['path']) === $config['id']) {
				return($drive);
			}
		}
		return(null);
	}

	function touch_mirror_state($constants, $folder) {
		# of the last backup's second copy: none / running / done / failed
		global $WORKING_DIR;
		$pending	= @json_decode((string)@file_get_contents($WORKING_DIR . '/data/mirror-pending.json'), true);
		if (!is_array($pending) or ($pending['folder'] ?? '') !== $folder) {
			return('none');
		}
		$task	= touch_disk_task_status($constants);
		if (!$task or (int)$task['started'] < (int)$pending['started'] - 2) {
			return('none');
		}
		if ($task['running']) {
			return('running');
		}
		return($task['exit'] === 0 ? 'done' : 'failed');
	}

	function touch_last_backup() {
		# the last verified backup (backup.py writes data/backup-history.jsonl): folder, files, bytes, missing, time; null after a day
		global $WORKING_DIR;
		$lines	= @file($WORKING_DIR . '/data/backup-history.jsonl', FILE_IGNORE_NEW_LINES) ?: array();
		$last	= $lines ? @json_decode(end($lines), true) : null;
		if (!is_array($last) or time() - (int)($last['time'] ?? 0) > 86400) {
			return(null);
		}
		global $constants;
		$where	= @json_decode((string)@file_get_contents($WORKING_DIR . '/data/last-backup.json'), true);
		return(array(
			'medium'	=> is_array($where) ? (string)($where['medium'] ?? '') : '',
			'mirror'	=> touch_mirror_state($constants, (string)($last['folder'] ?? '')),
			'folder'	=> (string)($last['folder'] ?? ''),
			'files'		=> (int)($last['files'] ?? 0),
			'ok'		=> (int)($last['ok'] ?? 0),
			'earlier'	=> (int)($last['earlier'] ?? 0),
			'bytes'		=> (int)($last['bytes'] ?? 0),
			'missing'	=> (int)($last['missing'] ?? 0),
			'time'		=> (int)$last['time'],
		));
	}

	function touch_card_known($uuid) {
		# a card that was backed up before (data/cards.json, written by backup.py): its client, crew and card, or null
		global $WORKING_DIR;
		if (!is_string($uuid) or $uuid === '') {
			return(null);
		}
		$registry	= @json_decode((string)@file_get_contents($WORKING_DIR . '/data/cards.json'), true);
		foreach (is_array($registry) && is_array($registry['cards'] ?? null) ? $registry['cards'] : array() as $entry) {
			if (is_array($entry) and ($entry['uuid'] ?? '') === $uuid) {
				foreach (array('client', 'crew', 'card') as $part) {
					if (!isset($entry[$part]) or !is_string($entry[$part]) or $entry[$part] === '') {
						return(null);
					}
				}
				return(array('client' => $entry['client'], 'crew' => $entry['crew'], 'card' => $entry['card'], 'event' => (string)($entry['event'] ?? ''), 'time' => (int)($entry['last'] ?? 0)));
			}
		}
		return(null);
	}

	function touch_card_average() {
		# the size of a card in bytes: the average of the last backups (backup.py writes data/backup-history.jsonl), or null
		global $WORKING_DIR;
		$lines	= @file($WORKING_DIR . '/data/backup-history.jsonl', FILE_IGNORE_NEW_LINES) ?: array();
		$sizes	= array();
		foreach (array_slice($lines, -10) as $line) {
			$entry	= @json_decode($line, true);
			if (is_array($entry) and (int)($entry['bytes'] ?? 0) > 1000000 and (int)($entry['earlier'] ?? 0) === 0) {
				$sizes[]	= (int)$entry['bytes'];
			}
		}
		return($sizes ? (int)(array_sum($sizes) / count($sizes)) : null);
	}

	function touch_cards_left($free) {
		$average	= touch_card_average();
		return($average && $free ? (int)floor($free * 0.97 / $average) : null);
	}

	function touch_drive_health($disk) {
		# health of a drive from its SMART data (smartctl, package smartmontools): temperature, wear, warnings; cached 5 minutes
		global $WORKING_DIR;
		if (!preg_match('~^/dev/(sd[a-z]+|nvme\d+n\d+)$~', $disk) or !is_executable('/usr/sbin/smartctl')) {
			return(array('available' => false));
		}
		$cache	= $WORKING_DIR . '/tmp/health-' . md5($disk) . '.json';
		$saved	= @json_decode((string)@file_get_contents($cache), true);
		if (is_array($saved) and time() - (int)($saved['time'] ?? 0) < 300) {
			return($saved);
		}
		$data	= @json_decode((string)shell_exec('timeout 10 sudo -n /usr/sbin/smartctl -j -a ' . escapeshellarg($disk) . ' 2>/dev/null'), true);
		$result	= array('available' => false, 'time' => time());
		if (is_array($data) and (isset($data['smart_status']) or isset($data['nvme_smart_health_information_log']))) {
			$nvme		= $data['nvme_smart_health_information_log'] ?? array();
			$temp		= $data['temperature']['current'] ?? ($nvme['temperature'] ?? null);
			$used		= $nvme['percentage_used'] ?? null;
			$spare		= $nvme['available_spare'] ?? null;
			$critical	= (int)($nvme['critical_warning'] ?? 0);
			$passed		= $data['smart_status']['passed'] ?? true;
			$result		= array(
				'available'	=> true,
				'time'		=> time(),
				'passed'	=> (bool)$passed,
				'temp'		=> $temp === null ? null : (int)$temp,
				'used'		=> $used === null ? null : (int)$used,
				'spare'		=> $spare === null ? null : (int)$spare,
				'hours'		=> isset($data['power_on_time']['hours']) ? (int)$data['power_on_time']['hours'] : null,
				'warn'		=> !$passed or $critical !== 0 or ($used !== null and $used >= 80) or ($spare !== null and $spare < 10) or ($temp !== null and $temp >= 70),
			);
		}
		@file_put_contents($cache, json_encode($result));
		return($result);
	}

	function touch_clock() {
		# the box's clock: the time, the time zone, whether it is synchronized with the internet, a clock battery (RTC)
		$show	= array();
		foreach (explode("\n", trim((string)shell_exec('timedatectl show -p Timezone -p NTPSynchronized 2>/dev/null'))) as $line) {
			if (strpos($line, '=') !== false) {
				[$key, $value]	= explode('=', $line, 2);
				$show[$key]		= trim($value);
			}
		}
		return(array(
			'time'		=> time(),
			'tz'		=> $show['Timezone'] ?? (date_default_timezone_get() ?: ''),
			'synced'	=> ($show['NTPSynchronized'] ?? 'no') === 'yes',
			'rtc'		=> file_exists('/dev/rtc0'),
			# the screen of the box itself has the box's clock: there "use this device's time" is of no use
			'local'		=> in_array($_SERVER['REMOTE_ADDR'] ?? '', array('127.0.0.1', '::1'), true),
		));
	}

	function touch_last_project() {
		# the project of the last backup and the card that comes next (Card 3 -> Card 4), or null
		global $WORKING_DIR;
		$last	= @json_decode((string)@file_get_contents($WORKING_DIR . '/data/last-project.json'), true);
		if (!is_array($last)) {
			return(null);
		}
		foreach (array('client', 'event', 'crew', 'card') as $part) {
			if (!isset($last[$part]) or !is_string($last[$part]) or $last[$part] === '') {
				return(null);
			}
		}
		$next	= preg_match('/^(.*?)(\d+)\s*$/u', $last['card'], $match) ? $match[1] . ((int)$match[2] + 1) : $last['card'];
		return(array('client' => $last['client'], 'event' => $last['event'], 'crew' => $last['crew'], 'card' => $last['card'], 'next' => $next));
	}

	function touch_projects_root($constants, $target) {
		# the mounted backup drive, or false (the lists then come from the saved names only)
		if ($target === 'flow') {
			# the drive chosen on the home screen
			$choice	= touch_target_choice($constants);
			$target	= is_array($choice) ? (string)($choice['kind'] ?? '') : '';
		}
		if (!in_array($target, array('usb', 'nvme'), true)) {
			return(false);
		}
		$path	= touch_medium_path($constants, 'target_' . $target);
		return($path === false ? false : realpath($path));
	}

	function touch_project_dirs($path) {
		# folders of a folder on the drive that can be client / crew / card names
		$names	= array();
		foreach (@scandir($path) ?: array() as $name) {
			if ($name === '.' or $name === '..' or str_starts_with($name, '.') or str_starts_with($name, '_') or !@is_dir($path . '/' . $name)) {
				continue;
			}
			if (in_array(strtolower($name), array('tims', 'internal', 'lost+found', 'system volume information', '$recycle.bin', 'recycler'), true)) {
				continue;
			}
			# folders made by earlier backups (named after the card), not clients
			if (preg_match('/^(\d{4}-\d\d-\d\d_|card_|\d{14}-\d{5})/', $name)) {
				continue;
			}
			$names[]	= $name;
		}
		natcasesort($names);
		return(array_values($names));
	}

	function touch_project_from_post() {
		# client / event / crew / card of a backup start: null (none: the usual folders) or array(client, event, crew, card)
		$client	= touch_project_name($_POST['client'] ?? '');
		if ($client === null) {
			return(null);
		}
		$event	= touch_project_name($_POST['event'] ?? '');
		$crew	= touch_project_name($_POST['crew'] ?? '');
		$card	= touch_project_name($_POST['card'] ?? '');
		if ($event === null or $crew === null or $card === null) {
			touch_fail('client, event, crew and card are needed');
		}
		return(array($client, $event, $crew, $card));
	}

	function touch_bool($value) {
		return(in_array($value, array(true, 1, '1', 'true', 'True', 'on'), true) ? 'True' : 'False');
	}

	function touch_backup_running() {
		global $constants;
		return(lbb_dashboard_backup_running($constants));
	}

	function touch_display_lines($constants) {
		# the latest message of the backup process, as shown on the hardware display
		$files	= glob($constants['const_DISPLAY_CONTENT_PATH'] . '/*.txt') ?: array();
		sort($files);
		$files	= array_reverse($files);
		$files[]	= $constants['const_DISPLAY_CONTENT_OLD_FILE'];

		# display.py deletes content files once shown: fall back to the next one
		$raw	= false;
		$file	= '';
		foreach ($files as $file) {
			$raw	= @file($file, FILE_IGNORE_NEW_LINES);
			if ($raw !== false) {
				break;
			}
		}
		if ($raw === false) {
			$raw	= array();
			$file	= '';
		}

		$entries	= array();
		foreach ($raw as $line) {
			$line	= trim($line);
			if ($line === '' or str_starts_with($line, 'set:')) {
				continue;
			}

			# split format prefix (":text", "s=hc:text", ...)
			$format	= '';
			if (preg_match('/^(s=([a-z]*))?:(.*)$/', $line, $matches)) {
				$format	= $matches[2];
				$line	= trim($matches[3]);
			}
			$entries[]	= array('format' => $format, 'text' => $line, 'pgbar' => str_starts_with($line, 'PGBAR='), 'image' => str_starts_with($line, 'IMAGE='));
		}

		# display.py appends lines of older messages (always as "s=b") to the shown file:
		# the current message ends at its first progress bar or its last non-basic line
		$cut	= -1;
		foreach ($entries as $index => $entry) {
			if ($entry['format'] !== 'b') {
				$cut	= $index;
			}
		}
		foreach ($entries as $index => $entry) {
			if ($entry['pgbar'] or $entry['image']) {
				$cut	= max($cut, $index);
				break;
			}
		}
		if ($cut >= 0) {
			$entries	= array_slice($entries, 0, $cut + 1);
		}

		$lines		= array();
		$progress	= null;
		$alert		= false;
		$image		= null;
		foreach ($entries as $entry) {
			if (str_contains($entry['format'], 'a')) {
				$alert	= true;
			}
			if ($entry['image']) {
				# only pictures inside the web root can be shown in the browser
				$path	= trim(substr($entry['text'], 6));
				if ($image === null and str_starts_with($path, $constants['const_WEB_ROOT_LBB'] . '/') and is_file($path)) {
					$image	= substr($path, strlen($constants['const_WEB_ROOT_LBB'])) . '?t=' . @filemtime($path);
				}
			} elseif ($entry['pgbar']) {
				$progress	= (float)preg_replace('/[^0-9\.]/', '', '0' . substr($entry['text'], 6));
				$progress	= max(0, min(100, $progress));
			} elseif ($entry['text'] !== '') {
				$lines[]	= $entry['text'];
			}
		}

		return(array(
			'lines'		=> array_slice($lines, 0, 8),
			'progress'	=> $progress,
			'alert'		=> $alert,
			'image'		=> $image,
			'time'		=> $file !== '' ? @filemtime($file) : null,
		));
	}

	function touch_oled($config, $constants) {
		# mirror of the hardware display, written by display.py
		if ($config['conf_DISP'] != 'display') {
			return(null);
		}
		$image	= $constants['const_DISPLAY_IMAGE_EXPORT_FILE'];
		clearstatcache(true, $image);
		$time	= @filemtime($image);
		return($time === false ? null : array(
			'url'		=> str_replace($constants['const_WEB_ROOT_LBB'], '', $image) . '?t=' . $time,
			'width'		=> (int)$config['conf_DISP_RESOLUTION_X'],
			'height'	=> (int)$config['conf_DISP_RESOLUTION_Y'],
		));
	}

	function touch_drive_name($device) {
		# name of the physical drive, so users can tell source and target apart:
		# the file system label, else the drive model (read from sysfs, cheap enough to poll)
		if (!str_starts_with($device, '/dev/')) {
			# cloud mounts ("remote:") and internal storage
			return(rtrim($device, ':'));
		}

		foreach (glob('/dev/disk/by-label/*') ?: array() as $link) {
			if (realpath($link) === realpath($device)) {
				# udev escapes special characters, e.g. "\x20" for a space
				return(preg_replace_callback('/\\\\x([0-9a-fA-F]{2})/', function($m) {return(chr(hexdec($m[1])));}, basename($link)));
			}
		}

		$disk	= preg_match('#^/dev/(nvme\d+n\d+|mmcblk\d+)#', $device, $matches) ? $matches[1] : preg_replace('#^/dev/([a-z]+)\d*$#', '$1', $device);
		$model	= trim((string)@file_get_contents("/sys/block/$disk/device/model"));
		return($model !== '' ? $model : basename($device));
	}

	function touch_storages($constants) {
		# mounted storages with their disk usage, read from /proc/mounts (cheap enough to poll)
		$mountpoints	= array(
			'usb_target'	=> $constants['const_MOUNTPOINT_USB_TARGET'],
			'usb_source'	=> $constants['const_MOUNTPOINT_USB_SOURCE'],
			'nvme_target'	=> $constants['const_MOUNTPOINT_NVME_TARGET'],
			'nvme_source'	=> $constants['const_MOUNTPOINT_NVME_SOURCE'],
			'cloud_target'	=> $constants['const_MOUNTPOINT_CLOUD_TARGET'],
			'cloud_source'	=> $constants['const_MOUNTPOINT_CLOUD_SOURCE'],
		);

		$mounted	= array();
		foreach (@file('/proc/mounts', FILE_IGNORE_NEW_LINES) ?: array() as $mount) {
			$fields	= explode(' ', $mount);
			if (count($fields) >= 3) {
				$mounted[str_replace('\\040', ' ', $fields[1])]	= $fields[0];
			}
		}

		$storages	= array();
		$add	= function($id, $path, $device) use (&$storages) {
			$total	= @disk_total_space($path);
			$free	= @disk_free_space($path);
			$storages[]	= array(
				'id'		=> $id,
				'path'		=> $path,
				'device'	=> $device,
				'name'		=> touch_drive_name($device),
				'total'		=> $total === false ? null : $total,
				'free'		=> $free === false ? null : $free,
			);
		};

		foreach ($mountpoints as $id => $mountpoint) {
			$path	= $constants['const_MEDIA_DIR'] . '/' . $mountpoint;
			if (isset($mounted[$path])) {
				$add($id, $path, $mounted[$path]);
			}
		}

		return($storages);
	}

	function touch_power($constants) {
		# under-voltage (weak power supply): USB drives disconnect, backups stop half way.
		# vcgencmd get_throttled: bit 0 = under-voltage now, bit 16 = since boot. Cached, it is polled.
		$cache	= $constants['const_WEB_ROOT_LBB'] . '/tmp/touch-throttled.txt';
		if (time() - (int)@filemtime($cache) > 30) {
			$output	= (string)shell_exec('sudo -n /usr/bin/vcgencmd get_throttled 2>/dev/null');
			@file_put_contents($cache, $output);
		} else {
			$output	= (string)@file_get_contents($cache);
		}
		if (!preg_match('/throttled=0x([0-9a-fA-F]+)/', $output, $matches)) {
			return(null);
		}
		$flags	= hexdec($matches[1]);
		return(array('undervoltage' => (bool)($flags & 0x1), 'undervoltage_since_boot' => (bool)($flags & 0x10000)));
	}

	function touch_pairing($constants) {
		# Bluetooth pairing of the Android app: the 6-digit code the phone asks for (lib_ble.py leaves it for a minute)
		$data	= @json_decode((string)@file_get_contents($constants['const_WEB_ROOT_LBB'] . '/tmp/ble-pairing.json'), true);
		if (!is_array($data) or !isset($data['code'], $data['time']) or time() - (int)$data['time'] > 60 or !preg_match('/^\d{6}$/', (string)$data['code'])) {
			return(null);
		}
		return(substr($data['code'], 0, 3) . ' ' . substr($data['code'], 3));
	}

	function touch_background($constants) {
		# thumbnails and database made after a backup (background.py): files done of all, or null
		$done	= 0;
		$total	= 0;
		foreach (glob($constants['const_WEB_ROOT_LBB'] . '/tmp/background/*.json') ?: array() as $file) {
			$data	= @json_decode((string)@file_get_contents($file), true);
			# a job ended by a power off leaves its file behind
			if (!is_array($data) or !isset($data['pid']) or !file_exists('/proc/' . (int)$data['pid'])) {
				continue;
			}
			$done	+= (int)$data['done'];
			$total	+= (int)$data['total'];
		}
		return($total > 0 ? array('done' => $done, 'total' => $total) : null);
	}

	function touch_share_info() {
		# network share \\<box>\media: user lbb, its password (the box's password when one is set: null)
		if (!is_file('/etc/samba/smb.conf')) {
			return(null);
		}
		$password	= @file_get_contents('/var/lib/little-backup-box/share-password');
		return(array('name' => 'media', 'user' => 'lbb', 'password' => $password === false ? null : trim($password)));
	}

	function touch_verify_info($constants) {
		# the check after the last backup (lib_verify): every file of the card against the backup drive
		$data	= @json_decode((string)@file_get_contents($constants['const_WEB_ROOT_LBB'] . '/tmp/verify-last.json'), true);
		if (!is_array($data) or !isset($data['files'])) {
			return(null);
		}
		return(array(
			'date'		=> date('Y-m-d H:i', (int)($data['time'] ?? 0)),
			'files'		=> (int)$data['files'],
			'ok'		=> (int)($data['ok'] ?? 0),
			'missing'	=> (int)($data['missing_count'] ?? 0) + (int)($data['different_count'] ?? 0),
			'empty'		=> (int)($data['empty_count'] ?? 0),
		));
	}

	function touch_ethernet() {
		# the cable's link speed in Mb/s, null without a cable
		foreach (glob('/sys/class/net/*') ?: array() as $device) {
			if (!preg_match('/^(eth|end|enx)/', basename($device)) or trim((string)@file_get_contents("$device/operstate")) !== 'up') {
				continue;
			}
			$speed	= (int)@file_get_contents("$device/speed");
			return(array('device' => basename($device), 'speed' => $speed > 0 ? $speed : null));
		}
		return(null);
	}

	function touch_backlight() {
		# the screen's backlight (DSI / official displays): its folder below /sys/class/backlight, the largest value and the
		# value now, or null (an HDMI monitor has none)
		$base	= getenv('LBB_BACKLIGHT_DIR') ?: '/sys/class/backlight';
		foreach (glob($base . '/*') ?: array() as $device) {
			$max	= (int)@file_get_contents($device . '/max_brightness');
			if ($max > 0 and is_file($device . '/brightness')) {
				return(array('path' => $device . '/brightness', 'max' => $max, 'value' => (int)@file_get_contents($device . '/brightness')));
			}
		}
		return(null);
	}

	function touch_screen_sleep() {
		# minutes without a touch until the box's screen goes off (0: never); 5 by default
		global $WORKING_DIR;
		$saved	= @json_decode((string)@file_get_contents($WORKING_DIR . '/data/screen.json'), true);
		$minutes	= is_array($saved) && isset($saved['sleep']) ? (int)$saved['sleep'] : 5;
		return(in_array($minutes, array(0, 1, 2, 5, 10), true) ? $minutes : 5);
	}

	function touch_after() {
		# what the box does when a backup is finished (stay on / sleep / off) and after how many minutes alone it powers off (0: never)
		global $WORKING_DIR;
		$saved	= @json_decode((string)@file_get_contents($WORKING_DIR . '/data/after.json'), true);
		$done	= is_array($saved) && in_array($saved['done'] ?? '', array('stay', 'sleep', 'off'), true) ? $saved['done'] : 'stay';
		$idle	= is_array($saved) && in_array((int)($saved['idle'] ?? 0), array(0, 30, 60, 120), true) ? (int)$saved['idle'] : 0;
		return(array('done' => $done, 'idle' => $idle));
	}

	function touch_backlight_set($backlight, $percent) {
		$percent	= max(5, min(100, (int)$percent));
		$value		= max(1, (int)round($backlight['max'] * $percent / 100));
		if (@file_put_contents($backlight['path'], (string)$value) === false) {
			shell_exec('echo ' . (int)$value . ' | sudo tee ' . escapeshellarg($backlight['path']) . ' > /dev/null 2>&1');
		}
		return($percent);
	}

	function touch_battery() {
		# the battery monitor (INA231 / INA219, lib_battery.py writes /run/lbb-battery.json every 2 s): null without a sensor
		$data	= @json_decode((string)@file_get_contents('/run/lbb-battery.json'), true);
		if (!is_array($data) or !isset($data['time'], $data['percent'], $data['voltage']) or time() - (int)$data['time'] > 15) {
			return(null);
		}
		return(array(
			'percent'	=> (int)$data['percent'],
			'state'		=> (string)($data['state'] ?? 'idle'),
			'voltage'	=> (float)$data['voltage'],
			'current'	=> (float)($data['current'] ?? 0),
			'power'		=> (float)($data['power'] ?? 0),
			'cells'		=> (int)($data['cells'] ?? 0),
			'minutes'	=> isset($data['minutes']) ? (int)$data['minutes'] : null,
		));
	}

	function touch_transfer_info() {
		# file transfer mode: a network cable with an address and the network share of the box (Samba), else null
		$ethernet	= touch_ethernet();
		$share		= touch_share_info();
		if (!$ethernet or !$share) {
			return(null);
		}
		$ip	= trim((string)shell_exec('ip -4 -o addr show dev ' . escapeshellarg($ethernet['device']) . " 2>/dev/null | awk '{print $4}' | cut -d/ -f1 | head -1"));
		if (!preg_match('/^\d+\.\d+\.\d+\.\d+$/', $ip)) {
			return(null);
		}
		return(array('speed' => $ethernet['speed'], 'ip' => $ip, 'name' => $share['name'], 'user' => $share['user'], 'password' => $share['password']) + touch_net_rate($ethernet['device']));
	}

	function touch_net_rate($device) {
		# bytes per second on the network cable since the last look: 'down' = to the box (a computer copies files to it), 'up' = from the box.
		# A transfer also counts as use of the box (tmp/remote-seen): the box does not power off while files are copied over the network.
		global $WORKING_DIR;
		$now	= microtime(true);
		$rx		= $tx = null;
		foreach (@file('/proc/net/dev', FILE_IGNORE_NEW_LINES) ?: array() as $line) {
			if (preg_match('/^\s*' . preg_quote($device, '/') . ':\s*(\d+)(?:\s+\d+){7}\s+(\d+)/', $line, $match)) {
				$rx	= (float)$match[1];
				$tx	= (float)$match[2];
			}
		}
		if ($rx === null) {
			return(array('down' => 0, 'up' => 0));
		}
		$file	= $WORKING_DIR . '/tmp/net-sample.json';
		$last	= @json_decode((string)@file_get_contents($file), true);
		if (!is_array($last) or ($last['device'] ?? '') !== $device or $now - (float)$last['t'] > 120 or $rx < $last['rx'] or $tx < $last['tx']) {
			@mkdir(dirname($file), 0775, true);
			@file_put_contents($file, json_encode(array('device' => $device, 't' => $now, 'rx' => $rx, 'tx' => $tx, 'down' => 0, 'up' => 0)), LOCK_EX);
			return(array('down' => 0, 'up' => 0));
		}
		if ($now - (float)$last['t'] < 2) {
			# looked at a moment ago (several screens ask): the same numbers
			return(array('down' => (int)$last['down'], 'up' => (int)$last['up']));
		}
		$seconds	= $now - (float)$last['t'];
		$down		= (int)(($rx - $last['rx']) / $seconds);
		$up			= (int)(($tx - $last['tx']) / $seconds);
		@file_put_contents($file, json_encode(array('device' => $device, 't' => $now, 'rx' => $rx, 'tx' => $tx, 'down' => $down, 'up' => $up)), LOCK_EX);
		if ($down + $up > 300000) {
			@mkdir($WORKING_DIR . '/tmp', 0775, true);
			@touch($WORKING_DIR . '/tmp/remote-seen');
			# the box fell asleep (fewer cores, lowest speed) and files are copied now: full speed again, the screen stays off
			if (is_file('/var/lib/little-backup-box/sleep-mode.state')) {
				shell_exec('sudo -n ' . escapeshellarg($WORKING_DIR . '/sleep-mode.sh') . ' wake > /dev/null 2>&1');
			}
		}
		return(array('down' => $down, 'up' => $up));
	}

	function touch_copying($constants) {
		# names of the files being copied (written by lib_backup.progressmonitor while copying)
		$file	= $constants['const_WEB_ROOT_LBB'] . '/tmp/backup-files.json';
		clearstatcache(true, $file);
		if (!is_file($file) or time() - (int)@filemtime($file) > 60) {
			return(null);
		}
		$data	= @json_decode((string)@file_get_contents($file), true);
		if (is_array($data)) {
			# the box's own clock: the page tells how old the numbers are by it (its own clock may differ)
			$data['now']	= microtime(true);
		}
		return(is_array($data) ? $data : null);
	}

	function touch_cpu_temp() {
		$temp	= @file_get_contents('/sys/class/thermal/thermal_zone0/temp');
		return($temp === false ? null : round((int)$temp / 1000, 1));
	}

	function touch_run_backup($WORKING_DIR, $args) {
		shell_exec("sudo $WORKING_DIR/stop_backup.sh");
		shell_exec("sudo python3 $WORKING_DIR/backup.py $args > /dev/null 2>&1 &");
	}

	function touch_finish_request() {
		# answer the browser first, then do long running work
		if (function_exists('fastcgi_finish_request')) {
			fastcgi_finish_request();
		}
	}

	function touch_parse_drives($blockdevices) {
		# partitions of attached drives (lsblk -J output), without the system disk and
		# without the EFI partition many USB drives carry next to the data partition
		$drives	= array();
		foreach ($blockdevices as $disk) {
			if (!preg_match('#^/dev/(sd[a-z]+|nvme\\d+n\\d+)$#', (string)$disk['path'])) {
				continue;
			}
			$partitions	= isset($disk['children']) ? $disk['children'] : array($disk);
			$system		= false;
			foreach ($partitions as $partition) {
				if (in_array($partition['mountpoint'], array('/', '/boot', '/boot/firmware', '[SWAP]'), true)) {
					$system	= true;
				}
			}
			if ($system) {
				continue;
			}
			foreach ($partitions as $partition) {
				$size	= (int)$partition['size'];
				if (empty($partition['fstype']) or $partition['fstype'] == 'swap') {
					continue;
				}
				# EFI system partition (drives formatted on a Mac, many SSDs), not a data partition
				if (strtoupper((string)$partition['label']) == 'EFI' or in_array(strtolower((string)($partition['parttype'] ?? '')), array('c12a7328-f81f-11d2-ba4b-00a0c93ec93b', '0xef'), true)) {
					continue;
				}
				$drives[]	= array(
					'path'			=> $partition['path'],
					'disk'			=> $disk['path'],
					'uuid'			=> (string)($partition['uuid'] ?? ''),
					'kind'			=> str_starts_with($disk['path'], '/dev/nvme') ? 'nvme' : 'usb',
					'name'			=> trim((string)($partition['label'] ?: ($disk['model'] ?: basename($partition['path'])))),
					'size'			=> $size,
					'mountpoint'	=> $partition['mountpoint'],
					'fstype'		=> $partition['fstype'],
					'label'			=> (string)($partition['label'] ?? ''),
				);
			}
		}
		return($drives);
	}

	function touch_attached_drives() {
		$json	= json_decode((string)shell_exec('lsblk -J -b -o NAME,PATH,SIZE,FSTYPE,LABEL,UUID,PARTTYPE,MOUNTPOINT,TYPE,MODEL 2>/dev/null'), true);
		return(touch_parse_drives(is_array($json) && isset($json['blockdevices']) ? $json['blockdevices'] : array()));
	}

	function touch_target_choice($constants, $choice = false) {
		# the drive picked as backup target on the home screen; kept until it is unplugged
		# (backups unmount all drives when they finish, the chosen one is mounted again)
		$file	= $constants['const_WEB_ROOT_LBB'] . '/tmp/touch-target.json';
		if ($choice === false) {
			$saved	= @json_decode((string)@file_get_contents($file), true);
			return(is_array($saved) ? $saved : null);
		}
		if ($choice === null) {
			@unlink($file);
		} else {
			@file_put_contents($file, json_encode($choice));
		}
		return($choice);
	}

	function touch_mount_target($WORKING_DIR, $drive, $background = false) {
		$command	= "sudo python3 $WORKING_DIR/lib_storage.py --Action mount --StorageName " . escapeshellarg($drive['kind']) . " --Role target --DeviceIdentifierPresetThis " . escapeshellarg($drive['path']) . " --WaitForDevice False > /dev/null 2>&1";
		shell_exec($background ? "$command &" : $command);
	}

	function touch_flow($config, $constants, $storages, $running) {
		# what the home screen guides through: 1. choose the backup drive, 2. insert the source
		global $WORKING_DIR;
		$drives		= touch_attached_drives();
		$choice		= touch_target_choice($constants);
		$mounted	= array();
		foreach ($storages as $storage) {
			$mounted[$storage['id']]	= $storage;
		}

		$find	= function($key, $value) use ($drives) {
			foreach ($drives as $drive) {
				if ($value !== '' and $drive[$key] === $value) {
					return($drive);
				}
			}
			return(null);
		};

		# target: a mounted target drive, else the remembered one
		$target	= null;
		foreach (array('usb_target', 'nvme_target') as $id) {
			if (isset($mounted[$id])) {
				# match by mount point (as lsblk reports it), device names are only the fallback
				$drive	= $find('mountpoint', $mounted[$id]['path']) ?: $find('path', (string)realpath($mounted[$id]['device'])) ?: $find('path', $mounted[$id]['device']);
				$target	= array(
					'state'	=> 'ready',
					'id'	=> $id,
					'name'	=> $drive ? $drive['name'] : $mounted[$id]['name'],
					'free'	=> $mounted[$id]['free'],
					'cards_left'	=> touch_cards_left($mounted[$id]['free']),
					'total'	=> $mounted[$id]['total'],
					'disk'	=> $drive ? $drive['disk'] : '',
					'path'	=> $drive ? $drive['path'] : $mounted[$id]['device'],
				);
				if ($drive and (!$choice or $choice['id'] !== ($drive['uuid'] ?: $drive['path']))) {
					$choice	= touch_target_choice($constants, array('id' => $drive['uuid'] ?: $drive['path'], 'kind' => $drive['kind'], 'name' => $drive['name']));
				}
				break;
			}
		}

		if (!$target and $choice) {
			$drive	= $find('uuid', $choice['id']) ?: $find('path', $choice['id']);
			if ($drive) {
				$target	= array('state' => 'mounting', 'id' => $drive['kind'] . '_target', 'name' => $drive['name'], 'free' => null, 'total' => $drive['size'], 'disk' => $drive['disk'], 'path' => $drive['path']);
				# mounted again in the background (throttled, never during a backup)
				$stamp	= $constants['const_WEB_ROOT_LBB'] . '/tmp/touch-automount.stamp';
				if (!$running and !touch_disk_task_running($constants) and empty($drive['mountpoint']) and time() - (int)@filemtime($stamp) > 20) {
					@touch($stamp);
					touch_mount_target($WORKING_DIR, $drive, true);
				}
			} else {
				# unplugged: ask again
				touch_target_choice($constants, null);
			}
		}

		# no target: the attached drives to choose from
		$source_mountpoints	= array(
			$constants['const_MEDIA_DIR'] . '/' . $constants['const_MOUNTPOINT_USB_SOURCE'],
			$constants['const_MEDIA_DIR'] . '/' . $constants['const_MOUNTPOINT_NVME_SOURCE'],
		);
		$candidates	= array();
		if (!$target) {
			foreach ($drives as $drive) {
				if (empty($drive['mountpoint']) or in_array($drive['mountpoint'], $source_mountpoints, true) or str_starts_with($drive['mountpoint'], touch_browse_dir($constants) . '/')) {
					$candidates[]	= array('path' => $drive['path'], 'name' => $drive['name'], 'size' => $drive['size'], 'kind' => $drive['kind']);
				}
			}
		}

		# sources: cards and USB drives that are not the target
		$sources	= array();
		foreach ($drives as $drive) {
			if ($drive['kind'] == 'usb' and !($target and $drive['disk'] === $target['disk'])) {
				$sources[]	= array('path' => $drive['path'], 'name' => $drive['name'], 'size' => $drive['size'], 'known' => touch_card_known($drive['uuid'] ?? ''));
			}
		}

		return(array(
			'target'		=> $target ?: array('state' => 'choose', 'id' => '', 'name' => '', 'path' => ''),
			'candidates'	=> $candidates,
			'sources'		=> $target ? $sources : array(),
		));
	}

	function touch_media_extensions($constants) {
		# file types shown in the photo views (same lists as backups and view.php)
		$extensions	= array();
		foreach (array('WEB_IMAGES', 'HEIC', 'RAW', 'TIF', 'VIDEO') as $list) {
			$extensions	= array_merge($extensions, explode(';', $constants['const_FILE_EXTENSIONS_LIST_' . $list]));
		}
		return(array_values(array_unique(array_filter(array_map('strtolower', $extensions)))));
	}

	function touch_medium_role_label($media_key) {
		# what a mounted drive is for, in plain words: the backup drive or the card / drive copied from
		if (str_starts_with($media_key, 'target_')) {
			return(touch_text(L::touch_drive_backup));
		}
		if (str_starts_with($media_key, 'source_')) {
			return(touch_text(L::touch_drive_source));
		}
		return(touch_text(lbb_dashboard_medium_label($media_key)));
	}

	function touch_find_drive($path) {
		foreach (touch_attached_drives() as $drive) {
			if ($drive['path'] === $path) {
				return($drive);
			}
		}
		return(null);
	}

	function touch_drive_role($constants, $drive) {
		# what the box uses a drive for: target_usb / source_usb / target_nvme / source_nvme, browse (read only), other (mounted by
		# something else), '' (not mounted)
		$mountpoint	= (string)$drive['mountpoint'];
		if ($mountpoint === '') {
			return('');
		}
		foreach (array('target_usb' => 'const_MOUNTPOINT_USB_TARGET', 'source_usb' => 'const_MOUNTPOINT_USB_SOURCE', 'target_nvme' => 'const_MOUNTPOINT_NVME_TARGET', 'source_nvme' => 'const_MOUNTPOINT_NVME_SOURCE') as $role => $constant) {
			if ($mountpoint === $constants['const_MEDIA_DIR'] . '/' . $constants[$constant]) {
				return($role);
			}
		}
		return(str_starts_with($mountpoint, touch_browse_dir($constants) . '/') ? 'browse' : 'other');
	}

	function touch_release_drive($constants, $drive, $forget = true) {
		# unmount a drive whatever mounted it. $forget: the chosen backup drive is forgotten, else the home screen mounts it
		# again (a check or repair keeps it: the home screen waits until the task is finished)
		global $WORKING_DIR;
		$choice	= touch_target_choice($constants);
		if ($forget and $choice and $choice['id'] === ($drive['uuid'] ?: $drive['path'])) {
			touch_target_choice($constants, null);
		}
		# a drive can be busy for a moment (previews still being read): a few tries
		for ($try = 0; $try < 6; $try++) {
			$current	= touch_find_drive($drive['path']);
			if (!$current or empty($current['mountpoint'])) {
				return(true);
			}
			$role	= touch_drive_role($constants, $current);
			if (in_array($role, array('target_usb', 'source_usb', 'target_nvme', 'source_nvme'), true)) {
				[$r, $k]	= explode('_', $role);
				shell_exec("sudo python3 $WORKING_DIR/lib_storage.py --Action umount --StorageName $k --Role $r > /dev/null 2>&1");
			} elseif ($role === 'browse') {
				touch_browse_umount($constants, $current['mountpoint']);
			} elseif ($role === 'other') {
				shell_exec('sudo umount ' . escapeshellarg($current['mountpoint']) . ' > /dev/null 2>&1');
			}
			usleep(800000);
		}
		$after	= touch_find_drive($drive['path']);
		return(!$after or empty($after['mountpoint']));
	}

	# disk tasks (check, repair, format): one at a time, run as root in the background, output kept for the UI
	function touch_disk_task_files($constants) {
		$dir	= $constants['const_WEB_ROOT_LBB'] . '/tmp';
		return(array($dir . '/touch-disk-task.json', $dir . '/touch-disk-task.log', $dir . '/touch-disk-task.exit'));
	}

	function touch_disk_task_running($constants) {
		[$json, $log, $exit]	= touch_disk_task_files($constants);
		$task	= @json_decode((string)@file_get_contents($json), true);
		return(is_array($task) and !is_file($exit) and is_dir('/proc/' . (int)$task['pid']));
	}

	function touch_task_progress_file($constants) {
		return($constants['const_WEB_ROOT_LBB'] . '/tmp/touch-task-progress.json');
	}

	function touch_disk_task_status($constants) {
		[$json, $log, $exit]	= touch_disk_task_files($constants);
		$task	= @json_decode((string)@file_get_contents($json), true);
		if (!is_array($task)) {
			return(null);
		}
		$lines	= @file($log, FILE_IGNORE_NEW_LINES) ?: array();
		$code	= is_file($exit) ? (int)trim((string)@file_get_contents($exit)) : null;
		# bar, files and free space of a copy or deletion (written by the task; only this task's)
		$progress_file	= touch_task_progress_file($constants);
		clearstatcache(true, $progress_file);
		$progress	= @json_decode((string)@file_get_contents($progress_file), true);
		if (!is_array($progress) or (int)@filemtime($progress_file) < (int)$task['started'] - 2) {
			$progress	= null;
		}
		return(array(
			'progress'	=> $progress,
			'title'		=> $task['title'],
			'device'	=> $task['device'],
			'started'	=> $task['started'],
			'running'	=> $code === null and is_dir('/proc/' . (int)$task['pid']),
			'exit'		=> $code,
			'log'		=> array_slice($lines, -60),
		));
	}

	function touch_changelog_entries($text) {
		# the entries of CHANGELOG.md ("- **#147 Title**: text" and its sub-bullets), newest first: number, title, short text
		$entries	= array();
		$current	= null;
		$plain		= function ($value) {
			$value	= preg_replace('/\[([^\]]*)\]\([^)]*\)/', '$1', $value);
			return(trim(preg_replace('/\s+/', ' ', str_replace(array('**', '*', '`'), '', $value))));
		};
		foreach (preg_split('/
?
/', $text) as $line) {
			if (preg_match('/^- \*\*#(\d+)\s+(.*?)\*\*:?\s*(.*)$/', $line, $match)) {
				if ($current) {
					$entries[]	= $current;
				}
				$current	= array('n' => (int)$match[1], 'title' => $plain($match[2]), 'text' => $plain($match[3]));
			} elseif ($current and preg_match('/^\s+- (.*)$/', $line, $match) and $current['text'] === '') {
				$current['text']	= $plain($match[1]);
			} elseif ($current and preg_match('/^(#|- )/', $line)) {
				$entries[]	= $current;
				$current	= null;
			}
		}
		if ($current) {
			$entries[]	= $current;
		}
		foreach ($entries as &$entry) {
			$entry['text']	= mb_strlen($entry['text']) > 220 ? rtrim(mb_substr($entry['text'], 0, 217)) . '…' : $entry['text'];
		}
		return($entries);
	}

	function touch_update_url() {
		# where the box takes its updates from
		return('https://github.com/keeratsawhney/backupbox.git');
	}

	function touch_disk_task_start($constants, $title, $device, $commands, $echo = true) {
		# $commands: shell commands run one after another; the first is the task, its exit code is the result
		# (the others only show the outcome, e.g. lsblk after formatting)
		[$json, $log, $exit]	= touch_disk_task_files($constants);
		@unlink($exit);
		$script	= '';
		foreach (array_values($commands) as $index => $command) {
			$script	.= ($echo ? 'echo ' . escapeshellarg('$ ' . $command) . '; ' : '') . $command . ($index === 0 ? '; rc=$?; ' : '; ');
		}
		$script	.= 'sync; echo $rc > ' . escapeshellarg($exit);
		$pid	= (int)shell_exec('sudo sh -c ' . escapeshellarg($script) . ' > ' . escapeshellarg($log) . ' 2>&1 & echo $!');
		@file_put_contents($json, json_encode(array('title' => $title, 'device' => $device, 'pid' => $pid, 'started' => time())));
	}

	function touch_fsck_command($fstype, $repair, $device) {
		$d	= escapeshellarg($device);
		switch ($fstype) {
			case 'exfat':	return($repair ? "fsck.exfat -p $d" : "fsck.exfat -n $d");
			case 'vfat':	return($repair ? "fsck.vfat -a $d" : "fsck.vfat -n $d");
			case 'ext2':
			case 'ext3':
			case 'ext4':	return($repair ? "e2fsck -f -p $d" : "e2fsck -f -n $d");
			case 'ntfs':
			case 'ntfs3':	return($repair ? "ntfsfix $d" : "ntfsfix -n $d");
			case 'hfsplus':	return($repair ? "fsck.hfsplus -p $d" : "fsck.hfsplus -n $d");
		}
		return(null);
	}

	function touch_format_command($fs, $device, $label) {
		# the drive keeps its name (label) where the file system allows it
		$d	= escapeshellarg($device);
		switch ($fs) {
			case 'exfat':	return('mkfs.exfat -L ' . escapeshellarg(substr($label, 0, 15)) . " $d");
			case 'vfat':	return('mkfs.vfat -F 32 -I -n ' . escapeshellarg(strtoupper(substr($label, 0, 11))) . " $d");
			case 'ext4':	return('mkfs.ext4 -F -L ' . escapeshellarg(substr($label, 0, 16)) . " $d");
			case 'ntfs':	return('mkfs.ntfs -f -L ' . escapeshellarg(substr($label, 0, 32)) . " $d");
		}
		return(null);
	}

	# file operations of the Files tab: paths are relative to the root of a mounted drive and must stay inside it
	function touch_file_target($root, $relative) {
		$relative	= trim(str_replace('\\', '/', (string)$relative), '/');
		if ($relative === '' or in_array('..', explode('/', $relative), true)) {
			return(false);
		}
		$full	= realpath($root . '/' . $relative);
		if ($full === false or !str_starts_with($full, $root . '/')) {
			return(false);
		}
		return($full);
	}

	function touch_valid_file_name($name) {
		$name	= trim((string)$name);
		return($name !== '' and $name !== '.' and $name !== '..' and !str_starts_with($name, '.') and strpbrk($name, "/\\\0") === false and strlen($name) <= 255);
	}

	function touch_drive_openable($constants, $drive) {
		# a drive the box has not mounted itself (as backup drive, source or read only):
		# not mounted at all, or mounted by something else (e.g. the desktop's automount under /media/<user>)
		$mountpoint	= (string)$drive['mountpoint'];
		if ($mountpoint === '') {
			return(true);
		}
		foreach (array('const_MOUNTPOINT_USB_TARGET', 'const_MOUNTPOINT_USB_SOURCE', 'const_MOUNTPOINT_NVME_TARGET', 'const_MOUNTPOINT_NVME_SOURCE') as $constant) {
			if ($mountpoint === $constants['const_MEDIA_DIR'] . '/' . $constants[$constant]) {
				return(false);
			}
		}
		return(!str_starts_with($mountpoint, touch_browse_dir($constants) . '/'));
	}

	function touch_is_video($ext, $constants) {
		$videos	= array_merge(explode(';', $constants['const_FILE_EXTENSIONS_LIST_VIDEO']), array('mov', 'mts', 'm4v', 'mkv', '3gp'));
		return(in_array(strtolower($ext), $videos, true));
	}

	function touch_browse_dir($constants) {
		# drives opened in the file browser are mounted read only below this folder, without a backup role
		return($constants['const_MEDIA_DIR'] . '/browse');
	}

	function touch_browse_key($drive) {
		return('browse:' . preg_replace('/[^A-Za-z0-9_-]/', '', $drive['uuid'] ?: basename($drive['path'])));
	}

	function touch_browse_mount($constants, $drive) {
		$mountpoint	= touch_browse_dir($constants) . '/' . substr(touch_browse_key($drive), 7);
		if (!empty($drive['mountpoint']) and touch_drive_openable($constants, $drive)) {
			shell_exec('sudo umount ' . escapeshellarg($drive['mountpoint']) . ' > /dev/null 2>&1');
		}
		# FAT/exFAT/NTFS have no owners: make the files readable for the web server
		$options	= in_array($drive['fstype'], array('vfat', 'exfat', 'ntfs', 'ntfs3'), true) ? 'ro,uid=33,gid=33' : 'ro';
		shell_exec('sudo mkdir -p ' . escapeshellarg($mountpoint) . ' && sudo mount -o ' . $options . ' ' . escapeshellarg($drive['path']) . ' ' . escapeshellarg($mountpoint) . ' > /dev/null 2>&1');
	}

	function touch_browse_umount($constants, $mountpoint) {
		if (str_starts_with($mountpoint, touch_browse_dir($constants) . '/')) {
			shell_exec('sudo umount ' . escapeshellarg($mountpoint) . ' > /dev/null 2>&1; sudo rmdir ' . escapeshellarg($mountpoint) . ' > /dev/null 2>&1');
		}
	}

	function touch_medium_path($constants, $key) {
		# mount path of a mounted medium, false otherwise (cheap: no database access)
		if (str_starts_with($key, 'browse:')) {
			$path	= touch_browse_dir($constants) . '/' . preg_replace('/[^A-Za-z0-9_-]/', '', substr($key, 7));
			return(str_contains((string)@file_get_contents('/proc/mounts'), ' ' . $path . ' ') ? $path : false);
		}
		$mountpoints	= array(
			'target_usb'	=> $constants['const_MOUNTPOINT_USB_TARGET'],
			'source_usb'	=> $constants['const_MOUNTPOINT_USB_SOURCE'],
			'target_nvme'	=> $constants['const_MOUNTPOINT_NVME_TARGET'],
			'source_nvme'	=> $constants['const_MOUNTPOINT_NVME_SOURCE'],
		);
		if ($key == 'internal') {
			return($constants['const_MEDIA_DIR'] . '/' . $constants['const_INTERNAL_BACKUP_DIR']);
		}
		if (!isset($mountpoints[$key])) {
			return(false);
		}
		$path	= $constants['const_MEDIA_DIR'] . '/' . $mountpoints[$key];
		return(str_contains((string)@file_get_contents('/proc/mounts'), ' ' . $path . ' ') ? $path : false);
	}

	function touch_folder_names($constants, $dir) {
		# every folder entry, sorted first (folders, then files, by name); hidden and technical names left out.
		# Only the requested page is described (size, date, thumbnail), so folders of thousands of files stay fast.
		$names	= array();
		foreach (scandir($dir) ?: array() as $name) {
			# hidden (".name", macOS "._name"), thumbnail folders and the database/ID files of the box
			if ($name === '.' or $name === '..' or str_starts_with($name, '.') or $name === 'tims' or $name === $constants['const_IMAGE_DATABASE_FILENAME'] or str_ends_with($name, '.lbbid')) {
				continue;
			}
			$names[]	= array('name' => $name, 'dir' => is_dir($dir . '/' . $name));
		}
		usort($names, function($a, $b) {
			return(($a['dir'] ? 0 : 1) <=> ($b['dir'] ? 0 : 1) ?: strnatcasecmp($a['name'], $b['name']));
		});
		return(array($names));
	}

	function touch_file_url($action, $medium, $relative) {
		# a file of a mounted drive, served by this API (the web server has no URL for /media)
		return('touch-api.php?action=' . $action . '&medium=' . rawurlencode($medium) . '&path=' . rawurlencode($relative));
	}

	function touch_send_file($path, $type, $cache, $download = '') {
		# a file with Range support (a video seeks), a download with its name
		$size	= (int)filesize($path);
		$start	= 0;
		$end	= $size - 1;
		while (ob_get_level()) {
			ob_end_clean();
		}
		header('Content-Type: ' . $type);
		header('Accept-Ranges: bytes');
		header('Cache-Control: ' . $cache);
		if ($download !== '') {
			header("Content-Disposition: attachment; filename*=UTF-8''" . rawurlencode($download));
		}
		if (isset($_SERVER['HTTP_RANGE']) and preg_match('/^bytes=(\d*)-(\d*)$/', $_SERVER['HTTP_RANGE'], $range) and ($range[1] !== '' or $range[2] !== '')) {
			if ($range[1] === '') {
				$start	= max(0, $size - (int)$range[2]);
			} else {
				$start	= (int)$range[1];
				$end	= $range[2] === '' ? $end : min($end, (int)$range[2]);
			}
			if ($start > $end or $start >= $size) {
				http_response_code(416);
				header('Content-Range: bytes */' . $size);
				exit();
			}
			http_response_code(206);
			header('Content-Range: bytes ' . $start . '-' . $end . '/' . $size);
		}
		header('Content-Length: ' . ($end - $start + 1));
		$handle	= fopen($path, 'rb');
		if ($handle) {
			fseek($handle, $start);
			$left	= $end - $start + 1;
			while ($left > 0 and !feof($handle)) {
				$chunk	= fread($handle, min(262144, $left));
				if ($chunk === false or $chunk === '') {
					break;
				}
				echo $chunk;
				$left	-= strlen($chunk);
				flush();
			}
			fclose($handle);
		}
		exit();
	}

	function touch_media_item($constants, $medium, $storage_path, $relative, $extra) {
		$file	= $storage_path . '/' . $relative;
		$name	= basename($relative);
		$ext	= strtoupper(pathinfo($name, PATHINFO_EXTENSION));
		$tims	= dirname($file) . '/tims/' . $name . '.JPG';

		$item	= array_merge(array(
			'name'		=> $name,
			'ext'		=> $ext,
			'date'		=> '',
			'rating'	=> 0,
			'video'		=> touch_is_video($ext, $constants),
			'url'		=> touch_file_url('file', $medium, $relative),
			# thumbnail made during backup (served as it is), else a preview made on demand
			'thumb'		=> touch_file_url('thumb', $medium, $relative),
		), $extra);

		if ($item['video']) {
			$item['file']	= touch_file_url('file', $medium, $relative);
			# GoPro low resolution copy (GH010001.MP4 -> GL010001.LRV), plays where the original codec (H.265) does not
			$preview	= dirname($file) . '/' . substr_replace(pathinfo($file, PATHINFO_FILENAME), 'L', 1, 1) . '.LRV';
			$item['preview']	= file_exists($preview) ? touch_file_url('file', $medium, (dirname($relative) === '.' ? '' : dirname($relative) . '/') . basename($preview)) : null;
		}

		return($item);
	}

	function touch_make_thumb($source, $thumb, $video, $raw, $size = 480) {
		# preview for a file without thumbnail: a video frame, the preview image embedded by the camera,
		# or the scaled picture. Never written to the drive, only into the cache on the system disk.
		$s		= escapeshellarg($source);
		$t		= escapeshellarg($thumb);
		$tmp	= $thumb . '.tmp';
		$magick	= is_executable('/usr/bin/magick') ? '/usr/bin/magick' : '/usr/bin/convert';

		if ($video) {
			# keyframes only: no decoding of every frame up to the second (4K HEVC is slow to decode on a Pi)
			$errors	= array();
			foreach (array('1', '0') as $second) {
				$output	= array();
				exec("timeout 60 ffmpeg -nostdin -loglevel error -skip_frame nokey -ss $second -i $s -an -sn -dn -frames:v 1 -vf scale=480:-2 -y -f image2 $t 2>&1", $output, $rc);
				if (@filesize($thumb) > 0) {
					return(null);
				}
				$errors[]	= $rc == 124 ? 'timeout' : (end($output) ?: "exit $rc");
			}
			return(implode('; ', $errors));
		}

		# a file the web server may not read (files copied as root onto a drive with owners): read as root, a preview only
		$sudo	= is_readable($source) ? '' : 'sudo -n ';
		$why	= array();
		# first the fast way, like a file manager: the picture decoded at a fraction of its size (JPEG draft mode), or the
		# preview the camera stored in a raw file; ImageMagick only if that does not work
		$output	= array();
		exec("$sudo timeout 100 python3 " . escapeshellarg(__DIR__ . '/lib_thumb_fast.py') . " $s $t $size " . ($size > 480 ? 88 : 80) . ' 2>&1', $output, $rc);
		if (@filesize($thumb) > 0) {
			return;
		}
		$why[]	= 'fast: ' . (end($output) ?: "exit $rc");
		# HEIF / HIF pictures were tried (and decoded under limits) by lib_heif.py: no second, unlimited ImageMagick decode
		if (in_array(strtolower(pathinfo($source, PATHINFO_EXTENSION)), array('heic', 'heif', 'hif'), true)) {
			return(implode('; ', $why));
		}
		if (!$raw) {
			$output	= array();
			exec("$sudo timeout 30 $magick -define jpeg:size=" . ($size * 2) . 'x' . ($size * 2) . ' ' . escapeshellarg($source . '[0]') . " -auto-orient -thumbnail {$size}x{$size} -quality " . ($size > 480 ? 88 : 80) . " jpg:$t 2>&1", $output, $rc);
			if (@filesize($thumb) > 0) {
				return;
			}
			$why[]	= 'magick: ' . (end($output) ?: "exit $rc");
			# no ImageMagick (or it refuses the file): Pillow does the same
			$python	= 'import sys; from PIL import Image, ImageOps; im = Image.open(sys.argv[1]); im.draft("RGB", (int(sys.argv[3]) * 2, int(sys.argv[3]) * 2)); im = ImageOps.exif_transpose(im).convert("RGB"); im.thumbnail((int(sys.argv[3]), int(sys.argv[3]))); im.save(sys.argv[2], "JPEG", quality=int(sys.argv[4]))';
			$output	= array();
			exec("$sudo timeout 30 python3 -c " . escapeshellarg($python) . " $s $t $size " . ($size > 480 ? 88 : 80) . ' 2>&1', $output, $rc);
			if (@filesize($thumb) > 0) {
				return;
			}
			$why[]	= 'pillow: ' . (end($output) ?: "exit $rc");
		}

		# the embedded preview is stored unrotated: the raw file says how to turn it
		$rotate	= array('3' => 180, '6' => 90, '8' => 270)[trim((string)shell_exec("$sudo timeout 20 exiftool -n -s3 -Orientation $s 2>/dev/null"))] ?? 0;
		foreach (array('PreviewImage', 'JpgFromRaw', 'ThumbnailImage') as $tag) {
			exec("$sudo timeout 20 exiftool -b -$tag $s > " . escapeshellarg($tmp) . " 2>/dev/null");
			if (@filesize($tmp) > 0) {
				exec("timeout 30 $magick " . escapeshellarg($tmp) . " -rotate $rotate -thumbnail {$size}x{$size} -quality " . ($size > 480 ? 88 : 80) . " jpg:$t 2>/dev/null");
				break;
			}
		}
		@unlink($tmp);
		return($why ? implode('; ', $why) : null);
	}

	# ---------- Wi-Fi (NetworkManager) ----------

	function touch_comitup_state() {
		# comitup (the Wi-Fi setup hotspot): installed and switched on?
		$installed	= is_file('/lib/systemd/system/comitup.service') || is_file('/usr/lib/systemd/system/comitup.service') || is_file('/etc/systemd/system/comitup.service');
		return(array('installed' => $installed, 'enabled' => $installed && trim((string)shell_exec('systemctl is-enabled comitup 2>/dev/null')) === 'enabled'));
	}

	function touch_nmcli($args) {
		# nmcli in terse mode: one array of fields per line ("\:" is a colon inside a field)
		$rows	= array();
		foreach (explode("\n", trim((string)shell_exec('sudo -n nmcli -t ' . $args . ' 2>/dev/null'))) as $line) {
			if ($line === '') {
				continue;
			}
			$rows[]	= array_map(function($field) {return(str_replace(array('\\:', '\\\\'), array(':', '\\'), $field));}, preg_split('/(?<!\\\\):/', $line));
		}
		return($rows);
	}

	function touch_wifi_device() {
		# the first Wi-Fi interface: array(device, state, connection) or null
		foreach (touch_nmcli('-f DEVICE,TYPE,STATE,CONNECTION device') as $row) {
			if (count($row) >= 4 and $row[1] === 'wifi') {
				return(array('device' => $row[0], 'state' => $row[2], 'connection' => $row[3] === '--' ? '' : $row[3]));
			}
		}
		return(null);
	}

	function touch_wifi_ssid($connection) {
		# the network name of a saved connection; NetworkManager names a connection made by netplan "netplan-wlan0-<name>"
		if ($connection === '') {
			return('');
		}
		foreach (touch_nmcli('-f 802-11-wireless.ssid connection show id ' . escapeshellarg($connection)) as $row) {
			if (isset($row[1]) and $row[1] !== '') {
				return($row[1]);
			}
		}
		return(preg_replace('/^netplan-[^-]+-/', '', $connection));
	}

	function touch_wifi_connections() {
		# saved Wi-Fi connections: name => array(ssid, mode) (mode 'ap': comitup's hotspot)
		$connections	= array();
		foreach (touch_nmcli('-f NAME,TYPE connection show') as $row) {
			if (count($row) >= 2 and $row[1] === '802-11-wireless') {
				$values	= array();
				foreach (touch_nmcli('-f 802-11-wireless.ssid,802-11-wireless.mode connection show id ' . escapeshellarg($row[0])) as $field) {
					$values[$field[0]]	= isset($field[1]) ? $field[1] : '';
				}
				$connections[$row[0]]	= array(
					'ssid'	=> isset($values['802-11-wireless.ssid']) ? $values['802-11-wireless.ssid'] : $row[0],
					'mode'	=> isset($values['802-11-wireless.mode']) ? $values['802-11-wireless.mode'] : '',
				);
			}
		}
		return($connections);
	}

	function touch_wifi_task_file($constants, $ext) {
		return($constants['const_WEB_ROOT_LBB'] . '/tmp/touch-wifi.' . $ext);
	}

	function touch_wifi_task($constants) {
		# the last connect request: array(ssid, running, ok, message) or null
		$ssid	= @file_get_contents(touch_wifi_task_file($constants, 'ssid'));
		if ($ssid === false) {
			return(null);
		}
		$exit	= @file_get_contents(touch_wifi_task_file($constants, 'exit'));
		$log	= trim((string)@file_get_contents(touch_wifi_task_file($constants, 'log')));
		return(array(
			'ssid'		=> $ssid,
			'running'	=> $exit === false,
			'ok'		=> $exit !== false && trim($exit) === '0',
			'message'	=> $log,
		));
	}

	$action	= isset($_REQUEST['action']) ? $_REQUEST['action'] : '';

	# a phone or computer is using the box (not its own screen): remembered, the box does not power off when left alone then
	if (!in_array($_SERVER['REMOTE_ADDR'] ?? '', array('127.0.0.1', '::1'), true) and time() - (int)@filemtime($WORKING_DIR . '/tmp/remote-seen') > 10) {
		@mkdir($WORKING_DIR . '/tmp', 0775, true);
		@touch($WORKING_DIR . '/tmp/remote-seen');
	}

	if ($_SERVER['REQUEST_METHOD'] === 'POST') {
		# simple cross site request protection: a html form can not set custom headers
		if (!isset($_SERVER['HTTP_X_LBB_TOUCH'])) {
			touch_fail('missing header', 403);
		}
	}

	switch ($action) {

		case 'automount':
			# every minute (cron_ip.sh): the backup drive stays mounted while the box is idle, so the network share
			# (\\<box>\media) and the app show it; never during a backup or a disk task (check, repair, format)
			if (touch_backup_running() or touch_disk_task_running($constants) or is_file($constants['const_CMD_RUNNER_LOCKFILE'])) {
				touch_respond(array('ok' => true, 'mounted' => false));
			}
			$drives	= touch_attached_drives();
			$choice	= touch_target_choice($constants);
			$drive	= null;
			foreach ($drives as $candidate) {
				if ($choice and $choice['id'] === ($candidate['uuid'] ?: $candidate['path'])) {
					$drive	= $candidate;
				}
			}
			# no drive chosen in the app: the largest NVMe drive
			if (!$drive) {
				foreach ($drives as $candidate) {
					if ($candidate['kind'] == 'nvme' and (!$drive or $candidate['size'] > $drive['size'])) {
						$drive	= $candidate;
					}
				}
			}
			if (!$drive or !empty($drive['mountpoint'])) {
				touch_respond(array('ok' => true, 'mounted' => (bool)$drive));
			}
			# the box's mount point of this kind is in use by another drive: leave it
			$mountpoint	= $constants['const_MEDIA_DIR'] . '/' . $constants[$drive['kind'] == 'nvme' ? 'const_MOUNTPOINT_NVME_TARGET' : 'const_MOUNTPOINT_USB_TARGET'];
			foreach ($drives as $candidate) {
				if ($candidate['mountpoint'] === $mountpoint) {
					touch_respond(array('ok' => true, 'mounted' => false));
				}
			}
			touch_mount_target($WORKING_DIR, $drive);
			touch_respond(array('ok' => true, 'mounted' => true));

		case 'brightness':
			# the brightness of the screen in percent (the saved value is set again after a start, by the box's own screen)
			$backlight	= touch_backlight();
			$local		= in_array($_SERVER['REMOTE_ADDR'], array('127.0.0.1', '::1'), true);
			if (!$backlight) {
				touch_respond(array('ok' => true, 'available' => false, 'sleep' => touch_screen_sleep(), 'after' => touch_after(), 'uptime' => (int)@file_get_contents('/proc/uptime'), 'local' => $local));
			}
			$file	= $WORKING_DIR . '/data/brightness.json';
			$saved	= @json_decode((string)@file_get_contents($file), true);
			$now	= (int)round(100 * $backlight['value'] / $backlight['max']);
			if (is_array($saved) and isset($saved['percent']) and in_array($_SERVER['REMOTE_ADDR'], array('127.0.0.1', '::1'), true) and abs($now - (int)$saved['percent']) > 2) {
				$now	= touch_backlight_set($backlight, (int)$saved['percent']);
			}
			touch_respond(array('ok' => true, 'available' => true, 'percent' => max(5, $now), 'sleep' => touch_screen_sleep(), 'after' => touch_after(), 'uptime' => (int)@file_get_contents('/proc/uptime'), 'local' => $local));

		case 'set_sleep':
			$minutes	= isset($_POST['minutes']) ? (int)$_POST['minutes'] : 5;
			if (!in_array($minutes, array(0, 1, 2, 5, 10), true)) {
				touch_fail('not a valid time');
			}
			@mkdir($WORKING_DIR . '/data', 0775, true);
			@file_put_contents($WORKING_DIR . '/data/screen.json', json_encode(array('sleep' => $minutes)), LOCK_EX);
			touch_respond(array('ok' => true, 'sleep' => $minutes));

		case 'set_after':
			$done	= isset($_POST['done']) ? (string)$_POST['done'] : touch_after()['done'];
			$idle	= isset($_POST['idle']) ? (int)$_POST['idle'] : touch_after()['idle'];
			if (!in_array($done, array('stay', 'sleep', 'off'), true) or !in_array($idle, array(0, 30, 60, 120), true)) {
				touch_fail('not a valid choice');
			}
			@mkdir($WORKING_DIR . '/data', 0775, true);
			@file_put_contents($WORKING_DIR . '/data/after.json', json_encode(array('done' => $done, 'idle' => $idle)), LOCK_EX);
			touch_respond(array('ok' => true, 'after' => touch_after()));

		case 'idle_off':
			# the box's own screen asks: nobody has touched it for the time chosen. Powers off only when nothing runs and no phone or
			# computer has used the box in that time either.
			if ($_SERVER['REQUEST_METHOD'] !== 'POST') {
				touch_fail('POST required', 405);
			}
			$minutes	= touch_after()['idle'];
			$seen		= (int)@filemtime($WORKING_DIR . '/tmp/remote-seen');
			if ($minutes === 0 or touch_backup_running() or touch_disk_task_running($constants) or time() - $seen < $minutes * 60) {
				touch_respond(array('ok' => true, 'off' => false));
			}
			ignore_user_abort(true);
			while (ob_get_level()) {
				ob_end_clean();
			}
			header('Content-Type: application/json; charset=utf-8');
			echo json_encode(array('ok' => true, 'off' => true));
			flush();
			touch_finish_request();
			exec("sudo python3 $WORKING_DIR/lib_poweroff.py poweroff > /dev/null 2>&1 &");
			exit();

		case 'screen_power':
			# the box's screen off (backlight 0) or on again (the saved brightness); only for the box's own screen
			if (!in_array($_SERVER['REMOTE_ADDR'], array('127.0.0.1', '::1'), true)) {
				touch_respond(array('ok' => true, 'changed' => false));
			}
			# the box sleeps with its screen: fewer processor cores, the lowest speed, a slow LED (sleep-mode.sh); a touch wakes it at once.
			# Never while a backup or a task on a drive runs.
			# Nor while a computer copies files over the network (file transfer mode): the screen goes off, the cores stay on.
			if (!empty($_POST['on']) or (!touch_backup_running() and !touch_disk_task_running($constants) and time() - (int)@filemtime($WORKING_DIR . '/tmp/remote-seen') > 60)) {
				shell_exec('sudo -n ' . escapeshellarg($WORKING_DIR . '/sleep-mode.sh') . (!empty($_POST['on']) ? ' wake' : ' sleep') . ' > /dev/null 2>&1');
			}
			$backlight	= touch_backlight();
			if (!$backlight) {
				touch_respond(array('ok' => true, 'changed' => false));
			}
			if (!empty($_POST['on'])) {
				$saved		= @json_decode((string)@file_get_contents($WORKING_DIR . '/data/brightness.json'), true);
				$percent	= is_array($saved) && isset($saved['percent']) ? (int)$saved['percent'] : 100;
				touch_backlight_set($backlight, $percent);
			} elseif (@file_put_contents($backlight['path'], '0') === false) {
				shell_exec('echo 0 | sudo tee ' . escapeshellarg($backlight['path']) . ' > /dev/null 2>&1');
			}
			touch_respond(array('ok' => true, 'changed' => true));

		case 'set_brightness':
			$backlight	= touch_backlight();
			if (!$backlight) {
				touch_fail('no adjustable screen brightness');
			}
			$percent	= touch_backlight_set($backlight, isset($_POST['percent']) ? (int)$_POST['percent'] : 100);
			@mkdir($WORKING_DIR . '/data', 0775, true);
			@file_put_contents($WORKING_DIR . '/data/brightness.json', json_encode(array('percent' => $percent)), LOCK_EX);
			touch_respond(array('ok' => true, 'percent' => $percent));

		case 'mirror':
			# Settings: the drive for the second copy
			$config		= touch_mirror_config();
			$candidates	= array();
			foreach (touch_mirror_candidates($constants) as $drive) {
				$candidates[]	= array('id' => $drive['uuid'] ?: $drive['path'], 'path' => $drive['path'], 'name' => $drive['name'], 'size' => $drive['size']);
			}
			$drive	= touch_mirror_drive($constants);
			touch_respond(array('ok' => true, 'config' => $config, 'ready' => $drive !== null, 'candidates' => $candidates, 'last' => touch_last_backup()));

		case 'mirror_set':
			$id		= isset($_POST['id']) ? (string)$_POST['id'] : '';
			$name	= '';
			if ($id !== '') {
				$found	= false;
				foreach (touch_mirror_candidates($constants) as $drive) {
					if (($drive['uuid'] ?: $drive['path']) === $id) {
						$found	= true;
						$name	= $drive['name'];
					}
				}
				if (!$found) {
					touch_fail(touch_text(L::touch_mount_failed));
				}
			}
			@mkdir($WORKING_DIR . '/data', 0775, true);
			@file_put_contents($WORKING_DIR . '/data/mirror.json', json_encode(array('id' => $id, 'name' => $name, 'auto' => $id !== '' && !empty($_POST['auto']))), LOCK_EX);
			touch_respond(array('ok' => true));

		case 'mirror_start':
			# the last backup (client / event / crew / card) is copied to the second drive and checked, as a disk task
			if (touch_backup_running() or touch_disk_task_running($constants) or is_file($constants['const_CMD_RUNNER_LOCKFILE'])) {
				touch_fail(touch_text(L::touch_running));
			}
			$last	= touch_last_backup();
			if (!$last or $last['folder'] === '' or $last['medium'] === '') {
				touch_fail('no backup to copy');
			}
			$drive	= touch_mirror_drive($constants);
			if (!$drive) {
				touch_fail(touch_text(L::touch_mirror_none));
			}
			$sroot	= touch_medium_path($constants, $last['medium']);
			$sroot	= $sroot === false ? false : realpath($sroot);
			$source	= $sroot === false ? false : touch_file_target($sroot, $last['folder']);
			if ($source === false or !is_dir($source)) {
				touch_fail('the backup folder is not there');
			}
			# the second drive: read only mounted by the box (like the Files tab opens a drive), made writable for the copy
			$key	= touch_browse_key($drive);
			if (touch_medium_path($constants, $key) === false) {
				touch_browse_mount($constants, $drive);
			}
			$droot	= touch_medium_path($constants, $key);
			if ($droot === false) {
				touch_fail(touch_text(L::touch_mount_failed));
			}
			$droot	= realpath($droot);
			$parent	= trim(dirname($last['folder']), './');
			@unlink(touch_task_progress_file($constants));
			$command	= 'python3 ' . escapeshellarg($WORKING_DIR . '/lib_copy.py') . ' --remount ' . escapeshellarg($droot) . ($parent !== '' ? ' --subpath ' . escapeshellarg($parent) : '') . ' --progress ' . escapeshellarg(touch_task_progress_file($constants)) . ' ' . escapeshellarg($droot) . ' ' . escapeshellarg($source);
			touch_disk_task_start($constants, str_replace(array('{folder}', '{drive}'), array($last['folder'], $drive['name']), touch_text(L::touch_mirror_task)), $drive['path'], array($command), false);
			@file_put_contents($WORKING_DIR . '/data/mirror-pending.json', json_encode(array('folder' => $last['folder'], 'started' => time())), LOCK_EX);
			touch_respond(array('ok' => true, 'task' => touch_disk_task_status($constants)));

		case 'drive_health':
			# System tab, Drives: the health of one drive (SMART)
			$path	= isset($_GET['path']) ? (string)$_GET['path'] : '';
			foreach (touch_attached_drives() as $drive) {
				if ($drive['path'] === $path) {
					touch_respond(array('ok' => true, 'health' => touch_drive_health($drive['disk'])));
				}
			}
			touch_respond(array('ok' => true, 'health' => array('available' => false)));

		case 'clock':
			touch_respond(array('ok' => true, 'clock' => touch_clock()));

		case 'set_time':
			# set the clock (date and time of the box's time zone, or the exact time of the device that asks) and the time zone
			if (touch_backup_running()) {
				touch_fail(touch_text(L::touch_running));
			}
			$epoch	= isset($_POST['epoch']) ? (int)$_POST['epoch'] : 0;
			if ($epoch === 0 and isset($_POST['year'])) {
				$stamp	= sprintf('%04d-%02d-%02d %02d:%02d:00', (int)$_POST['year'], (int)$_POST['month'], (int)$_POST['day'], (int)($_POST['hour'] ?? 0), (int)($_POST['minute'] ?? 0));
				$epoch	= (int)strtotime($stamp);
			}
			# between 2024 and 2100: anything else is a mistake
			if ($epoch < 1704067200 or $epoch > 4102444800) {
				touch_fail('the time is not valid');
			}
			$tz		= isset($_POST['tz']) ? (string)$_POST['tz'] : '';
			if ($tz !== '' and preg_match('~^[A-Za-z0-9_+/-]{1,64}$~', $tz) and in_array($tz, timezone_identifiers_list(), true)) {
				shell_exec('sudo timedatectl set-timezone ' . escapeshellarg($tz) . ' 2>&1');
			}
			shell_exec('sudo date -s ' . escapeshellarg('@' . $epoch) . ' 2>&1');
			# a clock battery keeps the time through a power loss
			if (file_exists('/dev/rtc0')) {
				shell_exec('sudo hwclock --systohc 2>&1');
			}
			touch_respond(array('ok' => true, 'clock' => touch_clock()));

		case 'jslog':
			# errors of the page in the box's own browser (it has no console): tmp/touch-js.log, short, for support
			if (in_array($_SERVER['REMOTE_ADDR'], array('127.0.0.1', '::1'), true)) {
				$log	= $WORKING_DIR . '/tmp/touch-js.log';
				if (@filesize($log) > 50000) {
					@unlink($log);
				}
				@file_put_contents($log, date('Y-m-d H:i:s') . "\t" . substr(str_replace(array("\r", "\n", "\t"), ' ', (string)($_POST['text'] ?? '')), 0, 300) . "\n", FILE_APPEND);
			}
			touch_respond(array('ok' => true));

		case 'set_theme':
			# the theme picked on the box's own screen (the kiosk browser forgets everything at each start): kept as the
			# configured theme, which the page starts with. Other devices keep their choice in their own browser.
			$theme	= isset($_POST['theme']) ? (string)$_POST['theme'] : '';
			if (!in_array($theme, array('light', 'dark', 'sepia', 'sage', 'studio'), true)) {
				touch_fail('unknown theme');
			}
			if (!in_array($_SERVER['REMOTE_ADDR'], array('127.0.0.1', '::1'), true)) {
				touch_respond(array('ok' => true, 'saved' => false));
			}
			$file	= $WORKING_DIR . '/config.cfg';
			$text	= (string)@file_get_contents($file);
			$line	= "conf_THEME='" . $theme . "'";
			$new	= preg_match('/^conf_THEME=.*$/m', $text) ? preg_replace('/^conf_THEME=.*$/m', $line, $text, 1) : rtrim($text, "\n") . "\n" . $line . "\n";
			$saved	= $text !== '' && @file_put_contents($file, $new, LOCK_EX) !== false;
			touch_respond(array('ok' => true, 'saved' => $saved));

		case 'ping':
			# the app's box search: an answer at once, also while a backup keeps the box busy
			touch_respond(array('ok' => true, 'box' => 'backupbox'));

		case 'status':
			$display	= touch_display_lines($constants);
			$running	= touch_backup_running();
			$storages	= touch_storages($constants);
			touch_respond(array(
				'ok'		=> true,
				'running'	=> $running,
				'display'	=> $display,
				'oled'		=> touch_oled($config, $constants),
				'storages'	=> $storages,
				'flow'		=> touch_flow($config, $constants, $storages, $running),
				'power'		=> touch_power($constants),
				'background'	=> touch_background($constants),
				'pairing'	=> touch_pairing($constants),
				'last_project'	=> touch_last_project(),
				'last_backup'	=> touch_last_backup(),
				'mirror'	=> (function() use ($constants) {
					$config	= touch_mirror_config();
					return($config['id'] === '' ? null : array('auto' => $config['auto'], 'name' => $config['name'], 'ready' => touch_mirror_drive($constants) !== null));
				})(),
				'transfer'	=> touch_transfer_info(),
				'battery'	=> touch_battery(),
				'copying'	=> $running ? touch_copying($constants) : null,
				'temp'		=> touch_cpu_temp(),
				'time'		=> time(),
			));

		case 'copying':
			# polled twice a second while a backup runs: only reads the file list written by the backup
			touch_respond(array('ok' => true, 'copying' => touch_copying($constants), 'running' => touch_backup_running()));

		case 'services':
			$services	= touch_get_services($config, $constants, $WORKING_DIR);

			$allowed	= array();
			foreach ($services['sources'] as $source) {
				foreach ($services['targets'] as $target) {
					if (touch_combination_allowed($source['id'], $target['id'])) {
						$allowed[$source['id']][]	= $target['id'];
					}
				}
			}

			touch_respond(array(
				'ok'		=> true,
				'sources'	=> $services['sources'],
				'targets'	=> $services['targets'],
				'allowed'	=> $allowed,
				'nvme'		=> $services['nvme'],
				'defaults'	=> array(
					'source'				=> $config['conf_BACKUP_DEFAULT_SOURCE'],
					'target'				=> $config['conf_BACKUP_DEFAULT_TARGET'],
					'move_files'			=> (bool)$config['conf_BACKUP_MOVE_FILES'],
					'rename_files'			=> (bool)$config['conf_BACKUP_RENAME_FILES'],
					'generate_thumbnails'	=> (bool)$config['conf_BACKUP_GENERATE_THUMBNAILS'],
					'update_exif'			=> (bool)$config['conf_BACKUP_UPDATE_EXIF'],
					'checksum'				=> (bool)$config['conf_BACKUP_CHECKSUM'],
					'power_off'				=> (bool)$config['conf_POWER_OFF'],
				),
			));

		case 'files':
			# search in a folder: the places (in the sorted list of the folder) of the names that contain the text, to jump to
			# them. No scan of the drives: the answer is instant, also for thousands of files.
			if (isset($_GET['find'])) {
				$key	= isset($_GET['medium']) ? (string)$_GET['medium'] : '';
				$root	= touch_medium_path($constants, $key);
				$root	= $root === false ? false : realpath($root);
				if ($root === false) {
					touch_fail('not found', 404);
				}
				$dir	= realpath($root . '/' . trim(isset($_GET['path']) ? (string)$_GET['path'] : '', '/'));
				if ($dir === false or !is_dir($dir) or ($dir !== $root and !str_starts_with($dir, $root . '/'))) {
					$dir	= $root;
				}
				[$names]	= touch_folder_names($constants, $dir);
				$needle		= mb_strtolower(trim((string)$_GET['find']));
				$matches	= array();
				if ($needle !== '') {
					foreach ($names as $place => $item) {
						if (mb_strpos(mb_strtolower($item['name']), $needle) !== false) {
							$matches[]	= $place;
							if (count($matches) >= 5000) {
								break;
							}
						}
					}
				}
				touch_respond(array('ok' => true, 'matches' => $matches, 'total' => count($names)));
			}

			# file browser of the touch UI: folders and files of a mounted drive, hidden and technical files left out
			# every attached drive: mounted ones (target, source) can be browsed, the others are mounted on request
			$attached	= touch_attached_drives();
			$drives		= array();
			foreach (array('target_usb', 'target_nvme', 'source_usb', 'source_nvme') as $media_key) {
				$mountpoint	= touch_medium_path($constants, $media_key);
				if ($mountpoint !== false) {
					$name	= '';
					foreach ($attached as $drive) {
						if ($drive['mountpoint'] === $mountpoint) {
							$name	= $drive['name'];
						}
					}
					$drives[]	= array('id' => $media_key, 'label' => touch_medium_role_label($media_key), 'name' => $name, 'mounted' => true);
				}
			}
			foreach ($attached as $drive) {
				# opened in the file browser (read only, no backup role): checked against the mounts themselves
				if (touch_medium_path($constants, touch_browse_key($drive)) !== false) {
					$drives[]	= array('id' => touch_browse_key($drive), 'label' => '', 'name' => $drive['name'], 'size' => $drive['size'], 'mounted' => true);
				} elseif (touch_drive_openable($constants, $drive)) {
					$drives[]	= array('id' => 'device:' . $drive['path'], 'label' => '', 'name' => $drive['name'], 'size' => $drive['size'], 'path' => $drive['path'], 'mounted' => false);
				}
			}

			$mounted	= array_values(array_filter($drives, function($drive) {return($drive['mounted']);}));
			if (!$mounted) {
				touch_respond(array('ok' => true, 'drives' => $drives, 'medium' => null, 'path' => '', 'entries' => array()));
			}

			$key	= isset($_GET['medium']) && in_array($_GET['medium'], array_column($mounted, 'id'), true) ? (string)$_GET['medium'] : $mounted[0]['id'];
			$root	= realpath(touch_medium_path($constants, $key));
			$sub	= trim(isset($_GET['path']) ? (string)$_GET['path'] : '', '/');
			$dir	= realpath($root . '/' . $sub);
			if ($dir === false or !is_dir($dir) or ($dir !== $root and !str_starts_with($dir, $root . '/'))) {
				$dir	= $root;
			}
			$sub	= ltrim(substr($dir, strlen($root)), '/');

			$extensions	= touch_media_extensions($constants);

			[$names]	= touch_folder_names($constants, $dir);
			$total	= count($names);

			$offset	= isset($_GET['offset']) ? max(0, (int)$_GET['offset']) : 0;
			$limit	= isset($_GET['limit']) ? max(1, min(1000, (int)$_GET['limit'])) : 400;

			# the folder of the latest backup (written by backup.py), tagged "New" with the folders that lead to it
			$last	= @json_decode((string)@file_get_contents($WORKING_DIR . '/data/last-backup.json'), true);
			$lastPath	= is_array($last) && ($last['medium'] ?? '') === $key ? trim((string)($last['path'] ?? ''), '/') : '';

			$entries	= array();
			foreach (array_slice($names, $offset, $limit) as $item) {
				$name		= $item['name'];
				$full		= $dir . '/' . $name;
				$relative	= ($sub === '' ? '' : $sub . '/') . $name;
				if ($item['dir']) {
					$entries[]	= array('type' => 'dir', 'name' => $name, 'path' => $relative, 'new' => $lastPath !== '' and ($lastPath === $relative or str_starts_with($lastPath, $relative . '/')));
					continue;
				}
				$ext	= strtolower(pathinfo($name, PATHINFO_EXTENSION));
				$media	= in_array($ext, $extensions, true);
				$entry	= touch_media_item($constants, $key, $root, $relative, array(
					'type'	=> 'file',
					'path'	=> $relative,
					'size'	=> @filesize($full),
					'date'	=> date('Y-m-d H:i', (int)@filemtime($full)),
					'url'	=> touch_file_url('file', $key, $relative),
					'media'	=> $media,
				));
				if (!$media) {
					$entry['thumb']	= null;
				}
				$entries[]	= $entry;
			}

			touch_respond(array(
				'ok'		=> true,
				'drives'	=> $drives,
				'medium'	=> $key,
				'path'		=> $sub,
				'entries'	=> $entries,
				'total'		=> $total,
				'offset'	=> $offset,
				'truncated'	=> $offset + count($entries) < $total,
			));

		case 'folder_size':
			# the size of a folder (the Files tab), or of the selected files and folders (paths = JSON list): the data in it, files and
			# folders, counted on request. Hidden files and the thumbnail folders (tims) are left out, like in the list. Counted at
			# the lowest priority; what takes longer than 60 seconds in all is reported as "so far".
			$key	= isset($_REQUEST['medium']) ? (string)$_REQUEST['medium'] : '';
			$root	= touch_medium_path($constants, $key);
			$root	= $root === false ? false : realpath($root);
			if ($root === false) {
				touch_fail('not found', 404);
			}
			$paths	= isset($_REQUEST['paths']) ? @json_decode((string)$_REQUEST['paths'], true) : array(isset($_REQUEST['path']) ? (string)$_REQUEST['path'] : '');
			if (!is_array($paths) or !$paths) {
				touch_fail('nothing selected', 400);
			}
			$again		= !empty($_REQUEST['again']);
			$deadline	= time() + 60;
			$partial	= false;
			$items		= array();
			foreach (array_slice($paths, 0, 200) as $path) {
				$target	= realpath($root . '/' . trim((string)$path, '/'));
				if ($target === false or ($target !== $root and !str_starts_with($target, $root . '/'))) {
					continue;
				}
				if (is_file($target)) {
					$items[]	= array('name' => basename($target), 'dir' => false, 'bytes' => (int)@filesize($target), 'files' => 1, 'folders' => 0);
					continue;
				}
				$cache	= $WORKING_DIR . '/tmp/folder-size-' . md5($target) . '.json';
				$saved	= @json_decode((string)@file_get_contents($cache), true);
				if (!$again and is_array($saved) and time() - (int)($saved['time'] ?? 0) < 300) {
					$items[]	= array('name' => basename($target), 'dir' => true, 'bytes' => (int)$saved['bytes'], 'files' => (int)$saved['files'], 'folders' => (int)$saved['folders']);
					continue;
				}
				$files	= $folders	= $bytes	= 0;
				$left	= max(1, $deadline - time());
				$pipe	= popen('timeout ' . $left . ' nice -n 19 ionice -c3 find ' . escapeshellarg($target) . ' -mindepth 1 \\( -name tims -o -name ".*" \\) -prune -o \\( -type f -o -type d \\) -printf "%y %s\\n" 2>/dev/null', 'r');
				$cut	= false;
				if ($pipe) {
					while (($line = fgets($pipe)) !== false) {
						if ($line[0] === 'f') {
							$files++;
							$bytes	+= (int)substr($line, 2);
						} else {
							$folders++;
						}
					}
					$cut	= pclose($pipe) === 124;
				}
				if ($cut) {
					$partial	= true;
				} else {
					@file_put_contents($cache, json_encode(array('time' => time(), 'bytes' => $bytes, 'files' => $files, 'folders' => $folders)), LOCK_EX);
				}
				$items[]	= array('name' => basename($target), 'dir' => true, 'bytes' => $bytes, 'files' => $files, 'folders' => $folders);
			}
			touch_respond(array(
				'ok'		=> true,
				'name'		=> count($items) === 1 ? $items[0]['name'] : '',
				'items'		=> count($items) > 1 ? $items : array(),
				'bytes'		=> array_sum(array_column($items, 'bytes')),
				'files'		=> array_sum(array_column($items, 'files')),
				'folders'	=> array_sum(array_column($items, 'folders')),
				'partial'	=> $partial,
				'free'		=> @disk_free_space($root) ?: null,
				'total'		=> @disk_total_space($root) ?: null,
			));

		case 'open_drive':
			# file browser: open an attached drive. It is mounted read only without a backup role;
			# only the drive chosen as backup drive on the home screen is mounted as target.
			if (touch_backup_running()) {
				touch_fail(touch_text(L::touch_running));
			}
			$path	= isset($_POST['path']) ? (string)$_POST['path'] : '';
			$drive	= null;
			foreach (touch_attached_drives() as $attached) {
				if ($attached['path'] === $path and touch_drive_openable($constants, $attached)) {
					$drive	= $attached;
				}
			}
			if (!$drive) {
				touch_fail(touch_text(L::touch_mount_failed));
			}
			$chosen	= touch_target_choice($constants);
			if ($chosen and $chosen['id'] === ($drive['uuid'] ?: $drive['path'])) {
				touch_mount_target($WORKING_DIR, $drive);
				$medium	= 'target_' . $drive['kind'];
			} else {
				touch_browse_mount($constants, $drive);
				$medium	= touch_browse_key($drive);
			}
			if (touch_medium_path($constants, $medium) === false) {
				touch_fail(touch_text(L::touch_mount_failed));
			}
			touch_respond(array('ok' => true, 'medium' => $medium));

		case 'thumb':
			$key	= isset($_GET['medium']) ? (string)$_GET['medium'] : '';
			$root	= touch_medium_path($constants, $key);
			$root	= $root === false ? false : realpath($root);
			$file	= $root === false ? false : realpath($root . '/' . (isset($_GET['path']) ? (string)$_GET['path'] : ''));
			if ($file === false or !str_starts_with($file, $root . '/') or !is_file($file)) {
				touch_fail('not found', 404);
			}
			$ext	= strtolower(pathinfo($file, PATHINFO_EXTENSION));
			if (!in_array($ext, touch_media_extensions($constants), true)) {
				touch_fail('not a media file', 404);
			}

			# the thumbnail made during the backup (tims/<name>.JPG): served as it is, nothing to make
			$tims	= dirname($file) . '/tims/' . basename($file) . '.JPG';
			if (empty($_GET['large']) and is_file($tims) and filesize($tims) > 0 and is_readable($tims)) {
				touch_send_file($tims, 'image/jpeg', 'max-age=604800');
			}

			$stat	= stat($file);
			$dir	= $constants['const_WEB_ROOT_LBB'] . '/tmp/touch-thumbs';
			@mkdir($dir, 0755, true);
			$thumb	= $dir . '/' . md5($file . '|' . $stat['size'] . '|' . $stat['mtime'] . '|3|' . (!empty($_GET['large']) ? 1 : 0)) . '.jpg';
			# cached=1 (lists): only a preview that exists is served, none is made (opening the file makes it)
			if (!empty($_GET['cached']) and !is_file($thumb)) {
				touch_fail('no preview yet', 404);
			}
			# a preview that could not be made is not tried again for 10 minutes (the photo lists refresh often)
			$failed	= $thumb . '.failed';
			if (!is_file($thumb) and is_file($failed) and time() - filemtime($failed) < 600) {
				touch_fail('no preview', 404);
			}
			if (!is_file($thumb)) {
				# one preview per file at a time: tiles shown twice do not start a second ffmpeg
				$lock	= fopen($thumb . '.lock', 'c');
				if ($lock) {
					flock($lock, LOCK_EX);
				}
				if (!is_file($thumb)) {
					if (in_array($ext, array('heic', 'heif', 'hif'), true) and empty($_GET['large'])) {
						# a HEIF / HIF picture is decoded ONCE (at the big size, which the viewer asks for next anyway); the small
						# preview is made from that: two decodes of a 24 MP picture would hold two web workers for a long time
						$big	= $dir . '/' . md5($file . '|' . $stat['size'] . '|' . $stat['mtime'] . '|3|1') . '.jpg';
						$error	= is_file($big) ? null : touch_make_thumb($file, $big, false, false, 1600);
						if (is_file($big) and filesize($big) > 0) {
							exec('timeout 20 python3 -c ' . escapeshellarg('import sys; from PIL import Image; im = Image.open(sys.argv[1]); im.draft("RGB", (960, 960)); im.thumbnail((480, 480)); im.convert("RGB").save(sys.argv[2], "JPEG", quality=80)') . ' ' . escapeshellarg($big) . ' ' . escapeshellarg($thumb) . ' 2>&1');
						}
					} else {
						$error	= touch_make_thumb($file, $thumb, touch_is_video($ext, $constants), in_array($ext, explode(';', $constants['const_FILE_EXTENSIONS_LIST_RAW']), true), !empty($_GET['large']) ? 1600 : 480);
					}
					if (!is_file($thumb) or filesize($thumb) == 0) {
						@unlink($thumb);
						# waiting for another picture's turn is no failure: asked again, it is made then
						if (strpos((string)$error, 'being decoded') === false) {
							@touch($failed);
						}
						# why: tmp/touch-thumbs/errors.log (kept short)
						$errorlog	= $dir . '/errors.log';
						if (@filesize($errorlog) > 100000) {
							@unlink($errorlog);
						}
						@file_put_contents($errorlog, date('Y-m-d H:i:s') . "\t" . $file . "\t" . ($error ?: 'no preview') . "\n", FILE_APPEND);
					}
				}
				if ($lock) {
					flock($lock, LOCK_UN);
					fclose($lock);
					@unlink($thumb . '.lock');
				}
			}
			if (!is_file($thumb) or filesize($thumb) == 0) {
				touch_fail('no preview', 404);
			}

			while (ob_get_level()) {
				ob_end_clean();
			}
			header('Content-Type: image/jpeg');
			header('Cache-Control: max-age=604800');
			header('Content-Length: ' . filesize($thumb));
			readfile($thumb);
			exit();

		case 'file':
			# a file of a mounted drive: the picture or video as it is (the viewer), or as a download (dl=1)
			$key	= isset($_GET['medium']) ? (string)$_GET['medium'] : '';
			$root	= touch_medium_path($constants, $key);
			$root	= $root === false ? false : realpath($root);
			$file	= $root === false ? false : realpath($root . '/' . (isset($_GET['path']) ? (string)$_GET['path'] : ''));
			if ($file === false or !str_starts_with($file, $root . '/') or !is_file($file) or !is_readable($file)) {
				touch_fail('not found', 404);
			}
			$types	= array('jpg' => 'image/jpeg', 'jpeg' => 'image/jpeg', 'png' => 'image/png', 'gif' => 'image/gif', 'webp' => 'image/webp', 'mp4' => 'video/mp4', 'm4v' => 'video/mp4', 'mov' => 'video/quicktime', 'mkv' => 'video/x-matroska', 'webm' => 'video/webm', 'lrv' => 'video/mp4');
			$ext	= strtolower(pathinfo($file, PATHINFO_EXTENSION));
			touch_send_file($file, !empty($_GET['dl']) ? 'application/octet-stream' : ($types[$ext] ?? 'application/octet-stream'), 'max-age=3600', !empty($_GET['dl']) ? basename($file) : '');

		case 'log':
			$lines	= isset($_GET['lines']) ? max(10, min(1000, (int)$_GET['lines'])) : 200;
			$log	= array();
			if (is_file($constants['const_LOGFILE'])) {
				exec("tail -n " . (int)$lines . " " . escapeshellarg($constants['const_LOGFILE']), $log);
			}
			touch_respond(array('ok' => true, 'lines' => $log));

		case 'sysinfo':
			$ips	= preg_split('/\s+/', trim((string)shell_exec('hostname -I 2>/dev/null')), -1, PREG_SPLIT_NO_EMPTY);
			$model	= trim(str_replace("\0", '', (string)@file_get_contents('/proc/device-tree/model')));
			$uptime	= (float)explode(' ', (string)@file_get_contents('/proc/uptime'))[0];
			$load	= function_exists('sys_getloadavg') ? sys_getloadavg() : array();

			$meminfo	= array();
			foreach (@file('/proc/meminfo', FILE_IGNORE_NEW_LINES) ?: array() as $line) {
				if (preg_match('/^(\w+):\s+(\d+)/', $line, $matches)) {
					$meminfo[$matches[1]]	= (int)$matches[2] * 1024;
				}
			}

			touch_respond(array(
				'ok'		=> true,
				'hostname'	=> gethostname(),
				'ips'		=> array_values(array_filter($ips, function($ip) {return(!str_starts_with($ip, 'fe80'));})),
				'model'		=> $model,
				'uptime'	=> (int)$uptime,
				'load'		=> $load,
				'temp'		=> touch_cpu_temp(),
				'mem_total'	=> isset($meminfo['MemTotal']) ? $meminfo['MemTotal'] : null,
				'mem_avail'	=> isset($meminfo['MemAvailable']) ? $meminfo['MemAvailable'] : null,
				'branch'	=> isset($constants['const_SOFTWARE_BRANCH']) ? $constants['const_SOFTWARE_BRANCH'] : '',
				'version'	=> preg_match('/^[0-9a-f]{7}/', trim((string)@file_get_contents($WORKING_DIR . '/VERSION')), $versionMatch) ? $versionMatch[0] : '',
				'storages'	=> touch_storages($constants),
				# Wi-Fi settings: the box's Wi-Fi interface and its connection
				'wifi'		=> (function() {
					$wifi	= touch_wifi_device();
					if ($wifi) {
						$wifi['ssid']	= touch_wifi_ssid($wifi['connection']);
					}
					return($wifi);
				})(),
				'ethernet'	=> touch_ethernet(),
				'battery'	=> touch_battery(),
				'verify'	=> touch_verify_info($constants),
				'clock'		=> touch_clock(),
				'share'		=> touch_share_info(),
			));

		case 'backup':
			$Source	= isset($_POST['source']) ? (string)$_POST['source'] : '';
			$Target	= isset($_POST['target']) ? (string)$_POST['target'] : '';

			# format check only, listing all services is slow; backup.py validates the names itself
			if (!preg_match('/^(anyusb|usb|internal|nvme|camera|ftp|cloud_rsync|cloud:[\w .@-]+)$/', $Source) or !preg_match('/^(usb|internal|nvme|cloud_rsync|cloud:[\w .@-]+|social:[a-z]+)$/', $Target)) {
				touch_fail('unknown source or target');
			}
			if (!touch_combination_allowed($Source, $Target)) {
				touch_fail(touch_text(L::box_backup_invalid_mode_combination_1 . ' ' . L::box_backup_invalid_mode_combination_2));
			}

			$project	= touch_project_from_post();
			$args	= "--SourceName " . escapeshellarg($Source) .
				" --TargetName " . escapeshellarg($Target) .
				($project && in_array($Target, array('usb', 'nvme'), true) ? ' --target-folder ' . escapeshellarg(implode('/', $project)) : '') .
				" --move-files " . touch_bool($_POST['move_files'] ?? false) .
				" --rename-files " . touch_bool($_POST['rename_files'] ?? false) .
				" --force-sync-database False" .
				" --generate-thumbnails " . touch_bool($_POST['generate_thumbnails'] ?? false) .
				" --update-exif " . touch_bool($_POST['update_exif'] ?? false) .
				" --checksum " . touch_bool($_POST['checksum'] ?? false) .
				" --power-off " . touch_bool($_POST['power_off'] ?? false);

			if ($project && in_array($Target, array('usb', 'nvme'), true)) {
				touch_projects_add($project[0], $project[1], $project[2], $project[3]);
			}
			touch_run_backup($WORKING_DIR, $args);
			touch_respond(array('ok' => true, 'message' => touch_text(L::main_backup_backup . ' ' . touch_service_label($Source) . ' ' . L::main_backup_to . ' ' . touch_service_label($Target) . ' ' . L::main_backup_initiated . '.')));

		case 'function':
			$Function	= isset($_POST['function']) ? (string)$_POST['function'] : '';
			$Target		= isset($_POST['target']) ? (string)$_POST['target'] : '';

			$functions	= array(
				# function => rename, sync database, thumbnails, exif
				'thumbnails'	=> array('False', 'False', 'True', 'False', L::main_function_thumbnails),
				'database'		=> array('False', 'True', 'False', 'False', L::main_function_sync),
				'exif'			=> array('False', 'False', 'False', 'True', L::main_function_exif),
				'rename'		=> array('True', 'False', 'False', 'False', L::main_backup_rename_checkbox_label),
			);
			if (!isset($functions[$Function]) or !in_array($Target, array('usb', 'internal', 'nvme'), true)) {
				touch_fail('unknown function or target');
			}
			[$rename, $sync, $thumbnails, $exif, $label]	= $functions[$Function];

			touch_run_backup($WORKING_DIR, "--SourceName $Function --TargetName $Target --rename-files $rename --force-sync-database $sync --generate-thumbnails $thumbnails --update-exif $exif --power-off False");
			touch_respond(array('ok' => true, 'message' => touch_text($label . ' ' . L::main_backup_on . ' ' . touch_service_label($Target) . '.')));

		case 'choose_target':
			# home screen step 1: the drive the user picked becomes the backup target
			if (touch_backup_running()) {
				touch_fail(touch_text(L::touch_running));
			}
			$path	= isset($_POST['path']) ? (string)$_POST['path'] : '';
			$drive	= null;
			foreach (touch_attached_drives() as $attached) {
				if ($attached['path'] === $path) {
					$drive	= $attached;
				}
			}
			if (!$drive) {
				touch_fail(touch_text(L::touch_mount_failed));
			}
			if (!empty($drive['mountpoint'])) {
				# mounted as source or opened in the file browser: becomes the target now
				if (str_starts_with($drive['mountpoint'], touch_browse_dir($constants) . '/')) {
					touch_browse_umount($constants, $drive['mountpoint']);
				} elseif ($drive['mountpoint'] === touch_medium_path($constants, 'source_' . $drive['kind'])) {
					shell_exec("sudo python3 $WORKING_DIR/lib_storage.py --Action umount --StorageName " . escapeshellarg($drive['kind']) . " --Role source > /dev/null 2>&1");
				} else {
					touch_fail(touch_text(L::touch_mount_failed));
				}
			}
			touch_target_choice($constants, array('id' => $drive['uuid'] ?: $drive['path'], 'kind' => $drive['kind'], 'name' => $drive['name']));
			touch_mount_target($WORKING_DIR, $drive);
			touch_respond(array('ok' => true, 'storages' => touch_storages($constants)));

		case 'change_target':
			# forget the backup drive (and unmount it), the home screen asks again
			if (touch_backup_running()) {
				touch_fail(touch_text(L::touch_running));
			}
			touch_target_choice($constants, null);
			foreach (array('usb', 'nvme') as $storage) {
				shell_exec("sudo python3 $WORKING_DIR/lib_storage.py --Action umount --StorageName $storage --Role target > /dev/null 2>&1");
			}
			touch_respond(array('ok' => true, 'storages' => touch_storages($constants)));

		case 'start':
			# home screen step 3: back up the inserted source to the chosen target, with the configured options
			if (touch_backup_running()) {
				touch_fail(touch_text(L::touch_running));
			}
			$storages	= touch_storages($constants);
			$flow		= touch_flow($config, $constants, $storages, false);
			if ($flow['target']['state'] != 'ready') {
				touch_fail(touch_text(L::touch_choose_target));
			}
			if (!$flow['sources']) {
				touch_fail(touch_text(L::touch_insert_source));
			}
			$source	= $flow['sources'][0];
			foreach ($flow['sources'] as $candidate) {
				if (isset($_POST['source']) and $candidate['path'] === $_POST['source']) {
					$source	= $candidate;
				}
			}
			$target_kind	= explode('_', $flow['target']['id'])[0];
			$target_device	= $flow['target']['path'];

			$project	= touch_project_from_post();
			if ($project) {
				touch_projects_add($project[0], $project[1], $project[2], $project[3]);
			}
			touch_run_backup($WORKING_DIR,
				"--SourceName usb --TargetName " . escapeshellarg($target_kind) .
				($project ? ' --target-folder ' . escapeshellarg(implode('/', $project)) : '') .
				" --device-identifier-preset-source " . escapeshellarg($source['path']) .
				" --device-identifier-preset-target " . escapeshellarg($target_device) .
				" --move-files " . touch_bool($config['conf_BACKUP_MOVE_FILES']) .
				" --rename-files " . touch_bool($config['conf_BACKUP_RENAME_FILES']) .
				" --force-sync-database False" .
				" --generate-thumbnails " . touch_bool($config['conf_BACKUP_GENERATE_THUMBNAILS']) .
				" --update-exif " . touch_bool($config['conf_BACKUP_UPDATE_EXIF']) .
				" --checksum " . touch_bool($config['conf_BACKUP_CHECKSUM']) .
				" --power-off " . touch_bool($config['conf_POWER_OFF'])
			);
			touch_respond(array('ok' => true, 'message' => $source['name'] . ' → ' . $flow['target']['name']));

		case 'projects':
			# the saved clients, events and crews, with the folders of the backup drive:
			# nothing -> clients; client -> its events; client + event -> its crews (with their cards)
			$target	= isset($_GET['target']) ? (string)$_GET['target'] : '';
			$client	= touch_project_name($_GET['client'] ?? '');
			$event	= touch_project_name($_GET['event'] ?? '');
			$data	= touch_projects_load();
			$root	= touch_projects_root($constants, $target);
			$byUse	= function($saved) {
				return(function($a, $b) use ($saved) {return(((int)($saved[$b]['used'] ?? 0)) <=> ((int)($saved[$a]['used'] ?? 0)) ?: strnatcasecmp((string)$b, (string)$a));});
			};

			if ($client === null) {
				$names	= array_keys($data['clients']);
				usort($names, $byUse($data['clients']));
				if ($root !== false) {
					foreach (touch_project_dirs($root) as $name) {
						if (!in_array($name, $names, true)) {
							$names[]	= $name;
						}
					}
				}
				touch_respond(array('ok' => true, 'clients' => array_map('strval', $names), 'last' => touch_last_project()));
			}

			$savedEvents	= isset($data['clients'][$client]['events']) && is_array($data['clients'][$client]['events']) ? $data['clients'][$client]['events'] : array();
			if ($event === null) {
				$names	= array_keys($savedEvents);
				usort($names, $byUse($savedEvents));
				if ($root !== false and is_dir($root . '/' . $client)) {
					foreach (touch_project_dirs($root . '/' . $client) as $name) {
						if (!in_array($name, $names, true)) {
							$names[]	= $name;
						}
					}
				}
				$counts	= array();
				foreach ($savedEvents as $eventName => $eventEntry) {
					$total	= 0;
					foreach (($eventEntry['crews'] ?? array()) as $crewEntry) {
						$total	+= count($crewEntry['cards'] ?? array());
					}
					$counts[(string)$eventName]	= $total;
				}
				touch_respond(array('ok' => true, 'client' => $client, 'events' => array_map('strval', $names), 'counts' => $counts));
			}

			$saved	= isset($savedEvents[$event]['crews']) && is_array($savedEvents[$event]['crews']) ? $savedEvents[$event]['crews'] : array();
			$names	= array_keys($saved);
			usort($names, $byUse($saved));
			$base	= $client . '/' . $event;
			if ($root !== false and is_dir($root . '/' . $base)) {
				foreach (touch_project_dirs($root . '/' . $base) as $name) {
					if (!in_array($name, $names, true)) {
						$names[]	= $name;
					}
				}
			}
			$crews	= array();
			foreach ($names as $name) {
				$name	= (string)$name;
				$cards	= isset($saved[$name]['cards']) && is_array($saved[$name]['cards']) ? $saved[$name]['cards'] : array();
				if ($root !== false and is_dir($root . '/' . $base . '/' . $name)) {
					$cards	= array_values(array_unique(array_merge($cards, touch_project_dirs($root . '/' . $base . '/' . $name))));
				}
				natcasesort($cards);
				$crews[]	= array('name' => $name, 'cards' => array_values($cards));
			}
			touch_respond(array('ok' => true, 'client' => $client, 'event' => $event, 'crews' => $crews, 'saved_crews' => $data['crews']));

		case 'project_create':
			# a new client (and event, crew): only the name is saved for the next time; the folders are made when data is
			# copied into them (a name without a copy leaves no empty folder on the drive)
			$client	= touch_project_name($_POST['client'] ?? '');
			$event	= touch_project_name($_POST['event'] ?? '');
			$crew	= touch_project_name($_POST['crew'] ?? '');
			if ($client === null or (($_POST['event'] ?? '') !== '' and $event === null) or (($_POST['crew'] ?? '') !== '' and $crew === null) or ($crew !== null and $event === null)) {
				touch_fail(touch_text(L::touch_project_name_invalid));
			}
			if (!touch_projects_add($client, $event, $crew)) {
				touch_fail('could not save');
			}
			touch_respond(array('ok' => true, 'client' => $client, 'event' => $event, 'crew' => $crew));

		case 'clearlog':
			# same as "Delete log" of the classic UI
			$logfile	= $constants['const_LOGFILE'];
			@unlink($logfile);
			if (@file_put_contents($logfile, "Little Backup Box\n") === false) {
				shell_exec("echo 'Little Backup Box' | sudo tee " . escapeshellarg($logfile) . " > /dev/null");
			}
			touch_respond(array('ok' => true));

		case 'stop':
			shell_exec("sudo $WORKING_DIR/stop_backup.sh");
			touch_respond(array('ok' => true, 'message' => touch_text(L::main_stopbackup_m)));

		case 'mount':
		case 'umount':
			$Storage	= isset($_POST['storage']) ? (string)$_POST['storage'] : '';
			$Role		= isset($_POST['role']) ? (string)$_POST['role'] : '';
			if (!in_array($Storage, array('usb', 'nvme'), true) or !in_array($Role, array('source', 'target'), true)) {
				touch_fail('unknown storage');
			}
			$preset	= '';
			if ($action == 'mount') {
				# lib_storage takes the first partition it finds, often the small EFI partition of a USB SSD:
				# name the data partition (from the attached drives), a source never on the target's disk
				$target_mountpoints	= array($constants['const_MEDIA_DIR'] . '/' . $constants['const_MOUNTPOINT_USB_TARGET'], $constants['const_MEDIA_DIR'] . '/' . $constants['const_MOUNTPOINT_NVME_TARGET']);
				$drives			= touch_attached_drives();
				$target_disks	= array();
				foreach ($drives as $drive) {
					if (in_array($drive['mountpoint'], $target_mountpoints, true)) {
						$target_disks[]	= $drive['disk'];
					}
				}
				$chosen	= touch_target_choice($constants);
				$found	= null;
				foreach ($drives as $drive) {
					$browsed	= !empty($drive['mountpoint']) && str_starts_with($drive['mountpoint'], touch_browse_dir($constants) . '/');
					if ($drive['kind'] !== $Storage or (!empty($drive['mountpoint']) and !$browsed) or ($Role == 'source' and in_array($drive['disk'], $target_disks, true))) {
						continue;
					}
					# a target: the drive chosen on the home screen first
					if ($found === null or ($Role == 'target' and $chosen and $chosen['id'] === ($drive['uuid'] ?: $drive['path']))) {
						$found	= $drive;
					}
				}
				if ($found === null) {
					# nothing to mount: the UI reports it
					touch_respond(array('ok' => true, 'storages' => touch_storages($constants)));
				}
				if (!empty($found['mountpoint'])) {
					# opened in the file browser: give it to the backup role
					touch_browse_umount($constants, $found['mountpoint']);
				}
				$preset	= ' --DeviceIdentifierPresetThis ' . escapeshellarg($found['path']) . ' --WaitForDevice False';
			}
			$command	= "sudo python3 $WORKING_DIR/lib_storage.py --Action $action --StorageName $Storage --Role $Role" . $preset;
			shell_exec("python3 $WORKING_DIR/lib_log.py 'execute' '' " . escapeshellarg($command) . " '1'");
			touch_respond(array('ok' => true, 'storages' => touch_storages($constants)));

		case 'drives':
			# System tab: every attached drive with what the box uses it for, and the running disk task
			$choice	= touch_target_choice($constants);
			$drives	= array();
			foreach (touch_attached_drives() as $drive) {
				$role	= touch_drive_role($constants, $drive);
				$total	= $drive['mountpoint'] ? @disk_total_space($drive['mountpoint']) : false;
				$free	= $drive['mountpoint'] ? @disk_free_space($drive['mountpoint']) : false;
				$drives[]	= array(
					'path'		=> $drive['path'],
					'name'		=> $drive['name'],
					'size'		=> $drive['size'],
					'fstype'	=> $drive['fstype'],
					'kind'		=> $drive['kind'],
					'role'		=> $role,
					'role_label'	=> in_array($role, array('target_usb', 'target_nvme', 'source_usb', 'source_nvme'), true) ? touch_medium_role_label($role) : '',
					'chosen'	=> $choice and $choice['id'] === ($drive['uuid'] ?: $drive['path']),
					'mounted'	=> !empty($drive['mountpoint']),
					'medium'	=> in_array($role, array('target_usb', 'target_nvme', 'source_usb', 'source_nvme'), true) ? $role : ($role === 'browse' ? touch_browse_key($drive) : null),
					'total'		=> $total === false ? null : $total,
					'free'		=> $free === false ? null : $free,
					'check'		=> touch_fsck_command($drive['fstype'], false, $drive['path']) !== null,
				);
			}
			touch_respond(array('ok' => true, 'drives' => $drives, 'task' => touch_disk_task_status($constants), 'running' => touch_backup_running()));

		case 'update_check':
			# Settings: is a newer version of the box on GitHub? (needs internet: offline = online false)
			$remote	= '';
			if (preg_match('/^([0-9a-f]{40})\s/', (string)shell_exec('timeout 12 git ls-remote ' . escapeshellarg(touch_update_url()) . ' HEAD 2>/dev/null'), $match)) {
				$remote	= $match[1];
			}
			$installed	= preg_match('/^[0-9a-f]{40}/', trim((string)@file_get_contents($WORKING_DIR . '/VERSION')), $match) ? $match[0] : '';

			# what is new: the entries of the changelog on GitHub that the installed one does not have yet
			$news	= array();
			if ($remote !== '' and $installed !== $remote) {
				$remoteLog	= (string)shell_exec('timeout 12 curl -fsL https://raw.githubusercontent.com/keeratsawhney/backupbox/main/CHANGELOG.md 2>/dev/null');
				$localLog	= (string)@file_get_contents($WORKING_DIR . '/CHANGELOG.md');
				$have		= array_column(touch_changelog_entries($localLog), 'n');
				$known		= $have ? max($have) : null;
				foreach (touch_changelog_entries($remoteLog) as $entry) {
					if ($known === null ? count($news) < 6 : $entry['n'] > $known) {
						$news[]	= $entry;
					}
				}
				$news	= array_slice($news, 0, 25);
			}
			touch_respond(array(
				'news'		=> $news,
				'ok'		=> true,
				'online'	=> $remote !== '',
				'remote'	=> substr($remote, 0, 7),
				'installed'	=> substr($installed, 0, 7),
				'current'	=> $remote !== '' and $installed === $remote,
			));

		case 'update_start':
			# Settings: download the latest version and install it (install-touch-ui.sh) as a task with a log window;
			# the screen session restarts at the end
			if (touch_backup_running() or touch_disk_task_running($constants) or is_file($constants['const_CMD_RUNNER_LOCKFILE'])) {
				touch_fail(touch_text(L::touch_running));
			}
			@unlink(touch_task_progress_file($constants));
			$folder	= '/tmp/lbb-update';
			$command	= 'rm -rf ' . $folder . '; git clone --depth 1 ' . escapeshellarg(touch_update_url()) . ' ' . $folder . ' && cd ' . $folder . ' && bash ./install-touch-ui.sh';
			touch_disk_task_start($constants, touch_text(L::touch_update_task), '', array($command), false);
			touch_respond(array('ok' => true, 'task' => touch_disk_task_status($constants)));

		case 'disk_task':
			touch_respond(array('ok' => true, 'task' => touch_disk_task_status($constants)));

		case 'wifi':
			# Wi-Fi state, saved and (with scan=1 freshly scanned) available networks
			$device	= touch_wifi_device();
			if (!$device) {
				touch_respond(array('ok' => true, 'available' => false));
			}

			$connections	= touch_wifi_connections();
			$active			= $device['connection'];
			$hotspot		= $active !== '' && isset($connections[$active]) && $connections[$active]['mode'] === 'ap';

			$saved	= array();
			foreach ($connections as $name => $connection) {
				if ($connection['mode'] !== 'ap') {
					$saved[]	= array('name' => $name, 'ssid' => $connection['ssid'], 'active' => $name === $active);
				}
			}

			$networks	= array();
			$current	= null;
			{
				# while the box runs its hotspot the radio can not scan: the networks it saw before (the list of NetworkManager) are shown
				$rescan	= $hotspot ? 'no' : (!empty($_REQUEST['scan']) ? 'yes' : 'auto');
				$savedSsids	= array_column($saved, 'ssid');
				foreach (touch_nmcli('-f IN-USE,SSID,SIGNAL,SECURITY device wifi list ifname ' . escapeshellarg($device['device']) . ' --rescan ' . $rescan) as $row) {
					if (count($row) < 4 or $row[1] === '') {
						continue;
					}
					$ssid	= $row[1];
					$inUse	= trim($row[0]) === '*';
					if (isset($networks[$ssid]) and $networks[$ssid]['signal'] >= (int)$row[2] and !$inUse) {
						continue;
					}
					$networks[$ssid]	= array(
						'ssid'		=> $ssid,
						'signal'	=> (int)$row[2],
						'security'	=> trim($row[3]) === '--' ? '' : trim($row[3]),
						'in_use'	=> $inUse || (isset($networks[$ssid]) && $networks[$ssid]['in_use']),
						'saved'		=> in_array($ssid, $savedSsids, true),
					);
				}
				$networks	= array_values($networks);
				usort($networks, function($a, $b) {return(($b['in_use'] <=> $a['in_use']) ?: ($b['saved'] <=> $a['saved']) ?: ($b['signal'] <=> $a['signal']));});

				if (!$hotspot and $active !== '' and isset($connections[$active])) {
					$current	= array('name' => $active, 'ssid' => $connections[$active]['ssid'], 'signal' => null);
					foreach ($networks as $network) {
						if ($network['in_use']) {
							$current['signal']	= $network['signal'];
						}
					}
				}
			}

			$ip	= '';
			foreach (touch_nmcli('-f IP4.ADDRESS device show ' . escapeshellarg($device['device'])) as $row) {
				if (isset($row[1]) and $ip === '') {
					$ip	= explode('/', $row[1])[0];
				}
			}

			touch_respond(array(
				'ok'			=> true,
				'available'		=> true,
				'device'		=> $device['device'],
				'state'			=> $device['state'],
				'hotspot'		=> $hotspot,
				'hotspot_ssid'	=> $hotspot ? $connections[$active]['ssid'] : '',
				'wifi_setup'	=> trim((string)shell_exec('systemctl is-active comitup-web 2>/dev/null')) === 'active',
				'comitup'		=> touch_comitup_state(),
				'current'		=> $current,
				'ip'			=> $ip,
				'saved'			=> $saved,
				'networks'		=> $networks,
				'task'			=> touch_wifi_task($constants),
			));

		case 'wifi_radio':
			# the Wi-Fi radio on while a network cable is connected (the box keeps it off then, file transfer mode):
			# stays on for 30 minutes (cron_ip.sh), a newly connected cable resets it
			if ($_SERVER['REQUEST_METHOD'] !== 'POST') {
				touch_fail('POST required', 405);
			}
			@touch($WORKING_DIR . '/tmp/wifi-keep-on');
			shell_exec('sudo -n nmcli radio wifi on > /dev/null 2>&1');
			touch_respond(array('ok' => true));

		case 'wifi_connect':
			# connect to a network; runs in the background: the phone may lose the box when it changes networks
			if ($_SERVER['REQUEST_METHOD'] !== 'POST') {
				touch_fail('POST required', 405);
			}
			$ssid		= isset($_POST['ssid']) ? (string)$_POST['ssid'] : '';
			$password	= isset($_POST['password']) ? (string)$_POST['password'] : '';
			$device		= touch_wifi_device();
			if ($ssid === '' or strlen($ssid) > 32 or !$device) {
				touch_fail(touch_text(L::touch_wifi_failed));
			}
			if ($password !== '' and (strlen($password) < 8 or strlen($password) > 63)) {
				touch_fail(touch_text(L::touch_wifi_password_length));
			}
			$task	= touch_wifi_task($constants);
			if ($task and $task['running']) {
				touch_fail(touch_text(L::touch_wifi_busy));
			}

			# a saved network without a new password: start the saved connection
			$savedName	= '';
			foreach (touch_wifi_connections() as $name => $connection) {
				if ($connection['ssid'] === $ssid and $connection['mode'] !== 'ap') {
					$savedName	= $name;
				}
			}

			if ($savedName !== '' and $password === '') {
				$command	= 'nmcli --wait 45 connection up id ' . escapeshellarg($savedName);
			} else {
				# a new or changed password: the profile is made anew (a failed new one is removed again)
				$command	= ($savedName !== '' ? 'nmcli connection delete id ' . escapeshellarg($savedName) . ' >/dev/null 2>&1; ' : '') .
					'nmcli --wait 45 device wifi connect ' . escapeshellarg($ssid) .
					($password !== '' ? ' password ' . escapeshellarg($password) : '') .
					' ifname ' . escapeshellarg($device['device']);
				$command	= '{ ' . $command . '; } || { rc=$?; nmcli connection delete id ' . escapeshellarg($ssid) . ' >/dev/null 2>&1; exit $rc; }';
			}

			$log	= touch_wifi_task_file($constants, 'log');
			$exit	= touch_wifi_task_file($constants, 'exit');
			@unlink($exit);
			@file_put_contents($log, '');
			file_put_contents(touch_wifi_task_file($constants, 'ssid'), $ssid);
			# a moment first: the answer reaches the phone before the box may leave the network
			shell_exec('sudo -n sh -c ' . escapeshellarg('sleep 1; ( ' . $command . ' ) > ' . escapeshellarg($log) . ' 2>&1; echo $? > ' . escapeshellarg($exit) . '; chown www-data ' . escapeshellarg($log) . ' ' . escapeshellarg($exit)) . ' > /dev/null 2>&1 &');

			touch_respond(array('ok' => true, 'ssid' => $ssid));

		case 'comitup_set':
			# the setup hotspot (comitup) as a fallback: on or off (it stays installed)
			if ($_SERVER['REQUEST_METHOD'] !== 'POST') {
				touch_fail('POST required', 405);
			}
			$state	= touch_comitup_state();
			if (!$state['installed']) {
				touch_fail('comitup is not installed');
			}
			if (!empty($_POST['on'])) {
				shell_exec('sudo -n systemctl enable --now comitup > /dev/null 2>&1');
			} else {
				# not while the box is the hotspot: the phone that sets it up would lose it
				$connections	= touch_wifi_connections();
				foreach (touch_nmcli('-f DEVICE,TYPE,STATE,CONNECTION device') as $row) {
					if (($row[1] ?? '') === 'wifi' and isset($connections[$row[3] ?? '']) and $connections[$row[3]]['mode'] === 'ap') {
						touch_fail('The box is running its hotspot: connect it to a Wi-Fi first.');
					}
				}
				shell_exec('sudo -n systemctl disable --now comitup comitup-web > /dev/null 2>&1');
			}
			touch_respond(array('ok' => true, 'comitup' => touch_comitup_state()));

		case 'wifi_forget':
			if ($_SERVER['REQUEST_METHOD'] !== 'POST') {
				touch_fail('POST required', 405);
			}
			$name			= isset($_POST['name']) ? (string)$_POST['name'] : '';
			$connections	= touch_wifi_connections();
			if (!isset($connections[$name]) or $connections[$name]['mode'] === 'ap') {
				touch_fail(touch_text(L::touch_wifi_failed));
			}
			shell_exec('sudo -n nmcli connection delete id ' . escapeshellarg($name) . ' > /dev/null 2>&1');
			touch_respond(array('ok' => true));

		case 'drive_action':
			# one drive: unmount, photo maintenance, check, repair, format
			$drive	= touch_find_drive(isset($_POST['path']) ? (string)$_POST['path'] : '');
			$do		= isset($_POST['do']) ? (string)$_POST['do'] : '';
			if (!$drive) {
				touch_fail(touch_text(L::touch_mount_failed));
			}
			if (touch_backup_running()) {
				touch_fail(touch_text(L::touch_running));
			}
			if (touch_disk_task_running($constants)) {
				touch_fail(touch_text(L::touch_task_busy));
			}

			if ($do === 'unmount') {
				if (!touch_release_drive($constants, $drive)) {
					touch_fail(touch_text(L::touch_umount_failed));
				}
				touch_respond(array('ok' => true, 'message' => touch_text(L::touch_umount_done)));
			}

			$functions	= array(
				# function => rename, sync database, thumbnails, exif
				'thumbnails'	=> array('False', 'False', 'True', 'False', L::main_function_thumbnails),
				'database'		=> array('False', 'True', 'False', 'False', L::main_function_sync),
				'exif'			=> array('False', 'False', 'False', 'True', L::main_function_exif),
				'rename'		=> array('True', 'False', 'False', 'False', L::main_backup_rename_checkbox_label),
			);
			if (isset($functions[$do])) {
				# runs on this drive as backup target; a drive opened read only or by something else is released first
				if (in_array(touch_drive_role($constants, $drive), array('browse', 'other'), true)) {
					touch_release_drive($constants, $drive);
				}
				[$rename, $sync, $thumbnails, $exif, $label]	= $functions[$do];
				touch_run_backup($WORKING_DIR, "--SourceName $do --TargetName " . escapeshellarg($drive['kind']) . " --rename-files $rename --force-sync-database $sync --generate-thumbnails $thumbnails --update-exif $exif --device-identifier-preset-target " . escapeshellarg($drive['path']) . " --power-off False");
				touch_respond(array('ok' => true, 'message' => touch_text($label . ': ' . $drive['name']), 'home' => true));
			}

			if ($do === 'check' or $do === 'repair') {
				$command	= touch_fsck_command($drive['fstype'], $do === 'repair', $drive['path']);
				if ($command === null) {
					touch_fail(touch_text(L::touch_fs_unsupported));
				}
				if (!touch_release_drive($constants, $drive, false)) {
					touch_fail(touch_text(L::touch_umount_failed));
				}
				touch_disk_task_start($constants, touch_text(($do === 'repair' ? L::touch_repair : L::touch_check) . ': ' . $drive['name']), $drive['path'], array($command));
				touch_respond(array('ok' => true, 'task' => touch_disk_task_status($constants)));
			}

			if ($do === 'format') {
				$fs		= isset($_POST['fs']) ? (string)$_POST['fs'] : '';
				$label	= preg_replace('/[^A-Za-z0-9 _-]/', '', (string)($drive['label'] ?? '')) ?: 'LBB';
				$command	= touch_format_command($fs, $drive['path'], $label);
				if ($command === null) {
					touch_fail(touch_text(L::touch_fs_unsupported));
				}
				# the name typed by the user must match: nothing is formatted by a stray tap
				if ((string)($_POST['confirm'] ?? '') !== $drive['name']) {
					touch_fail(touch_text(L::touch_format_confirm_mismatch));
				}
				if (!touch_release_drive($constants, $drive)) {
					touch_fail(touch_text(L::touch_umount_failed));
				}
				touch_disk_task_start($constants, touch_text(L::touch_format . ': ' . $drive['name'] . ' (' . $fs . ')'), $drive['path'], array($command, 'lsblk -f ' . escapeshellarg($drive['path'])));
				touch_respond(array('ok' => true, 'task' => touch_disk_task_status($constants)));
			}

			touch_fail('unknown drive action');

		case 'file_op':
			# Files tab: delete or rename on a mounted drive; drives opened read only are writable for this moment only
			$medium	= isset($_POST['medium']) ? (string)$_POST['medium'] : '';
			$op		= isset($_POST['op']) ? (string)$_POST['op'] : '';
			$root	= touch_medium_path($constants, $medium);
			if ($root === false or $medium === 'internal') {
				touch_fail(touch_text(L::touch_mount_failed));
			}
			$root	= realpath($root);
			if (touch_backup_running() or touch_disk_task_running($constants)) {
				touch_fail(touch_text(L::touch_running));
			}
			$paths	= isset($_POST['paths']) ? json_decode((string)$_POST['paths'], true) : null;
			if (!is_array($paths) or !$paths or count($paths) > 500) {
				touch_fail('nothing selected');
			}
			$targets	= array();
			foreach ($paths as $relative) {
				$full	= touch_file_target($root, $relative);
				if ($full === false) {
					touch_fail('invalid path');
				}
				$targets[]	= $full;
			}

			$readonly	= str_starts_with($medium, 'browse:');
			if ($readonly) {
				# a device mount, or a bind mount (a drive the system had mounted): both made writable
				shell_exec('sudo mount -o remount,rw ' . escapeshellarg($root) . ' > /dev/null 2>&1; sudo mount -o remount,bind,rw ' . escapeshellarg($root) . ' > /dev/null 2>&1');
			}
			$failed	= 0;
			if ($op === 'rename' and count($targets) === 1) {
				$name	= isset($_POST['name']) ? trim((string)$_POST['name']) : '';
				if (!touch_valid_file_name($name)) {
					touch_fail(touch_text(L::touch_invalid_name));
				}
				$full	= $targets[0];
				$new	= dirname($full) . '/' . $name;
				if (file_exists($new)) {
					touch_fail(touch_text(L::touch_name_exists));
				}
				exec('sudo mv -n -- ' . escapeshellarg($full) . ' ' . escapeshellarg($new) . ' 2>&1', $output, $rc);
				$tims	= dirname($full) . '/tims/' . basename($full) . '.JPG';
				if ($rc === 0 and is_file($tims)) {
					shell_exec('sudo mv -n -- ' . escapeshellarg($tims) . ' ' . escapeshellarg(dirname($full) . '/tims/' . $name . '.JPG') . ' > /dev/null 2>&1');
				}
				$failed	= ($rc !== 0 or !file_exists($new)) ? 1 : 0;
			} else {
				touch_fail('unknown file operation');
			}
			if ($readonly) {
				# back to read only for this mount point only (never the whole file system behind a bind mount)
				shell_exec('sudo mount -o remount,bind,ro ' . escapeshellarg($root) . ' > /dev/null 2>&1');
			}
			# photo lists read the drive again
			foreach (glob($constants['const_WEB_ROOT_LBB'] . '/tmp/touch-files-*.json') ?: array() as $cache) {
				@unlink($cache);
			}
			if ($failed) {
				touch_fail(touch_text(L::touch_file_op_failed));
			}
			touch_respond(array('ok' => true));

		case 'file_mkdir':
			# Files tab: a new folder (destination of a copy); a drive opened read only is writable for this moment only
			$medium	= isset($_POST['medium']) ? (string)$_POST['medium'] : '';
			$root	= touch_medium_path($constants, $medium);
			if ($root === false or $medium === 'internal') {
				touch_fail(touch_text(L::touch_mount_failed));
			}
			if (touch_backup_running() or touch_disk_task_running($constants)) {
				touch_fail(touch_text(L::touch_running));
			}
			$root	= realpath($root);
			$parent	= isset($_POST['path']) ? trim((string)$_POST['path'], '/') : '';
			$dir	= $parent === '' ? $root : touch_file_target($root, $parent);
			$name	= isset($_POST['name']) ? trim((string)$_POST['name']) : '';
			if ($dir === false or !is_dir($dir)) {
				touch_fail('invalid path');
			}
			if (!touch_valid_file_name($name)) {
				touch_fail(touch_text(L::touch_invalid_name));
			}
			if (file_exists($dir . '/' . $name)) {
				touch_fail(touch_text(L::touch_name_exists));
			}
			$readonly	= str_starts_with($medium, 'browse:');
			if ($readonly) {
				shell_exec('sudo mount -o remount,rw ' . escapeshellarg($root) . ' > /dev/null 2>&1; sudo mount -o remount,bind,rw ' . escapeshellarg($root) . ' > /dev/null 2>&1');
			}
			exec('sudo mkdir -- ' . escapeshellarg($dir . '/' . $name) . ' 2>&1', $output, $rc);
			if ($readonly) {
				shell_exec('sudo mount -o remount,bind,ro ' . escapeshellarg($root) . ' > /dev/null 2>&1');
			}
			if ($rc !== 0 or !is_dir($dir . '/' . $name)) {
				touch_fail(touch_text(L::touch_file_op_failed));
			}
			touch_respond(array('ok' => true, 'path' => ($parent === '' ? '' : $parent . '/') . $name));

		case 'delete_start':
			# Files tab: delete folders and files as a task (lib_delete.py): a big folder takes longer than a request may,
			# and the window shows the progress and the free space before and after
			if (touch_backup_running() or touch_disk_task_running($constants) or is_file($constants['const_CMD_RUNNER_LOCKFILE'])) {
				touch_fail(touch_text(L::touch_running));
			}
			$medium	= isset($_POST['medium']) ? (string)$_POST['medium'] : '';
			$root	= touch_medium_path($constants, $medium);
			if ($root === false or $medium === 'internal') {
				touch_fail(touch_text(L::touch_mount_failed));
			}
			$root	= realpath($root);
			$paths	= isset($_POST['paths']) ? json_decode((string)$_POST['paths'], true) : null;
			if (!is_array($paths) or !$paths or count($paths) > 500) {
				touch_fail('nothing selected');
			}
			$targets	= array();
			foreach ($paths as $relative) {
				$full	= touch_file_target($root, $relative);
				if ($full === false) {
					touch_fail('invalid path');
				}
				$targets[]	= $full;
			}
			$device	= '';
			$name	= $medium;
			foreach (touch_attached_drives() as $drive) {
				if ($drive['mountpoint'] === $root) {
					$device	= $drive['path'];
					$name	= $drive['name'];
				}
			}
			@unlink(touch_task_progress_file($constants));
			$command	= 'python3 ' . escapeshellarg($WORKING_DIR . '/lib_delete.py') . ' --root ' . escapeshellarg($root) . (str_starts_with($medium, 'browse:') ? ' --remount' : '') . ' --progress ' . escapeshellarg(touch_task_progress_file($constants)) . ' --db ' . escapeshellarg($constants['const_IMAGE_DATABASE_FILENAME']);
			foreach ($targets as $full) {
				$command	.= ' ' . escapeshellarg($full);
			}
			touch_disk_task_start($constants, str_replace(array('{n}', '{drive}'), array(count($targets), $name), touch_text(L::touch_delete_task)), $device, array($command), false);
			# photo lists read the drive again
			foreach (glob($constants['const_WEB_ROOT_LBB'] . '/tmp/touch-files-*.json') ?: array() as $cache) {
				@unlink($cache);
			}
			touch_respond(array('ok' => true, 'task' => touch_disk_task_status($constants)));

		case 'copy_start':
			# Files tab: copy the selected folders and files to a folder of any drive (lib_copy.py as a disk task:
			# progress in the task sheet, the copy is verified file by file). Copy only: nothing is deleted or overwritten.
			if (touch_backup_running() or touch_disk_task_running($constants) or is_file($constants['const_CMD_RUNNER_LOCKFILE'])) {
				touch_fail(touch_text(L::touch_running));
			}
			$source	= isset($_POST['medium']) ? (string)$_POST['medium'] : '';
			$dest	= isset($_POST['dest_medium']) ? (string)$_POST['dest_medium'] : '';
			$sroot	= touch_medium_path($constants, $source);
			$droot	= touch_medium_path($constants, $dest);
			if ($sroot === false or $droot === false or $source === 'internal' or $dest === 'internal') {
				touch_fail(touch_text(L::touch_mount_failed));
			}
			$sroot	= realpath($sroot);
			$droot	= realpath($droot);
			$paths	= isset($_POST['paths']) ? json_decode((string)$_POST['paths'], true) : null;
			if (!is_array($paths) or !$paths or count($paths) > 200) {
				touch_fail('nothing selected');
			}
			$sources	= array();
			foreach ($paths as $relative) {
				$full	= touch_file_target($sroot, $relative);
				if ($full === false) {
					touch_fail('invalid path');
				}
				$sources[]	= $full;
			}
			$folder	= isset($_POST['dest_path']) ? trim((string)$_POST['dest_path'], '/') : '';
			$dfull	= $folder === '' ? $droot : touch_file_target($droot, $folder);
			if ($dfull === false or !is_dir($dfull)) {
				touch_fail('invalid destination');
			}
			foreach ($sources as $full) {
				if (is_dir($full) and ($dfull === $full or str_starts_with($dfull . '/', $full . '/'))) {
					touch_fail(touch_text(L::touch_copy_into_itself));
				}
			}

			# the drive the copy goes to (named in the task sheet); a drive opened read only is made writable by the copy
			$device	= '';
			$name	= $dest;
			foreach (touch_attached_drives() as $drive) {
				if ($drive['mountpoint'] === $droot) {
					$device	= $drive['path'];
					$name	= $drive['name'];
				}
			}
			@unlink(touch_task_progress_file($constants));
			$command	= 'python3 ' . escapeshellarg($WORKING_DIR . '/lib_copy.py') . (str_starts_with($dest, 'browse:') ? ' --remount ' . escapeshellarg($droot) : '') . ' --progress ' . escapeshellarg(touch_task_progress_file($constants)) . ' ' . escapeshellarg($dfull);
			foreach ($sources as $full) {
				$command	.= ' ' . escapeshellarg($full);
			}
			touch_disk_task_start($constants, str_replace(array('{n}', '{drive}'), array(count($sources), $name), touch_text(L::touch_copy_task)), $device, array($command), false);
			touch_respond(array('ok' => true, 'task' => touch_disk_task_status($constants)));

		case 'power':
			$mode	= isset($_POST['mode']) ? (string)$_POST['mode'] : '';
			if (!in_array($mode, array('reboot', 'poweroff'), true)) {
				touch_fail('unknown power mode');
			}
			ignore_user_abort(true);
			$message	= $mode == 'reboot' ? L::main_reboot_m : L::main_shutdown_m;
			while (ob_get_level()) {
				ob_end_clean();
			}
			header('Content-Type: application/json; charset=utf-8');
			echo json_encode(array('ok' => true, 'message' => touch_text($message)), JSON_UNESCAPED_UNICODE);
			flush();
			touch_finish_request();
			exec("sudo python3 $WORKING_DIR/lib_poweroff.py $mode > /dev/null 2>&1 &");
			exit();

		default:
			touch_fail('unknown action');
	}
?>
