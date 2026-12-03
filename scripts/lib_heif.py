#!/usr/bin/env python3

# HEIF / HEIC / HIF pictures (Sony and Canon cameras write .HIF: 10-bit HEVC, 24 MP and more) are slow and hungry to decode:
# a full decode takes seconds and a lot of memory on a Pi, and several of them at once (a screen full of previews, a backup's
# thumbnails) used to freeze the whole box. Here they are made safe:
#   - the preview the camera stored in the file (a small JPEG) is used when there is one: no decoding at all
#   - otherwise ONE decode at a time on the whole box (a lock), at the lowest priority, with a limit of memory and time
#   - a decode that takes too long is stopped with all its helpers, never left hanging
#
# Usage: lib_heif.py <source> <destination.jpg> <size> <quality>        (exit code 0: destination written)

import fcntl
import io
import os
import resource
import shutil
import signal
import subprocess
import sys
import tempfile
import time

LOCK_FILE			= '/tmp/lbb-heif.lock'
LOCK_WAIT_SEC		= 45
DECODE_TIMEOUT_SEC	= 40
MEMORY_LIMIT		= 1536 * 1024 * 1024


def _limits():
	# in the child: its own process group (killed as a whole), lowest priority, a ceiling for the memory
	os.setsid()
	try:
		os.nice(19)
	except OSError:
		pass
	try:
		resource.setrlimit(resource.RLIMIT_AS, (MEMORY_LIMIT, MEMORY_LIMIT))
	except (ValueError, OSError):
		pass


def run(command, timeout=DECODE_TIMEOUT_SEC, **kwargs):
	# a command under limits; True when it finished with exit code 0. On a timeout the whole process group is killed.
	environment = dict(os.environ, OMP_NUM_THREADS='1', MAGICK_THREAD_LIMIT='1')
	try:
		process = subprocess.Popen(command, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, preexec_fn=_limits, env=environment, **kwargs)
	except OSError:
		return False
	try:
		return process.wait(timeout=timeout) == 0
	except subprocess.TimeoutExpired:
		try:
			os.killpg(process.pid, signal.SIGKILL)
		except OSError:
			process.kill()
		process.wait()
		return False


class one_at_a_time:
	# a lock for the whole box: a second decode waits for the first
	def __enter__(self):
		self.file = open(LOCK_FILE, 'a+')
		try:
			os.chmod(LOCK_FILE, 0o666)
		except OSError:
			pass
		end = time.time() + LOCK_WAIT_SEC
		while True:
			try:
				fcntl.flock(self.file, fcntl.LOCK_EX | fcntl.LOCK_NB)
				return self
			except OSError:
				if time.time() > end:
					self.file.close()
					raise TimeoutError('another HEIF picture is being decoded')
				time.sleep(0.3)

	def __exit__(self, *args):
		try:
			fcntl.flock(self.file, fcntl.LOCK_UN)
		finally:
			self.file.close()


def _save(image, destination, size, quality):
	from PIL import Image, ImageOps
	image = ImageOps.exif_transpose(image).convert('RGB')
	image.thumbnail((size, size))
	temporary = destination + '.tmp'
	image.save(temporary, 'JPEG', quality=quality)
	os.replace(temporary, destination)


def _embedded(source, destination, size, quality):
	# the small JPEG the camera stored in the file, when it is big enough for the wanted size
	from PIL import Image
	for tag in ('PreviewImage', 'ThumbnailImage'):
		try:
			data = subprocess.run(['exiftool', '-b', '-' + tag, source], capture_output=True, timeout=20).stdout
		except (OSError, subprocess.TimeoutExpired):
			continue
		if len(data) < 2000 or data[:2] != b'\xff\xd8':
			continue
		try:
			image = Image.open(io.BytesIO(data))
			if max(image.size) < min(size, 480) and tag != 'PreviewImage':
				continue
			image.draft('RGB', (size * 2, size * 2))
			# the preview is stored upright for HEIF files (rotation is part of the container)
			image = image.convert('RGB')
			image.thumbnail((size, size))
			temporary = destination + '.tmp'
			image.save(temporary, 'JPEG', quality=quality)
			os.replace(temporary, destination)
			return True
		except Exception:
			continue
	return False


def _decoded(source, destination, size, quality):
	# a real decode (one at a time, limited): the tools of libheif, else ImageMagick under the same limits
	folder = tempfile.mkdtemp(prefix='lbb-heif-')
	try:
		out = os.path.join(folder, 'out.jpg')
		attempts = []
		if shutil.which('heif-thumbnailer'):
			attempts.append(['heif-thumbnailer', '-s', str(size), source, out])
		if shutil.which('heif-convert'):
			attempts.append(['heif-convert', '-q', str(quality), source, out])
		magick = shutil.which('magick') or shutil.which('convert')
		if magick:
			attempts.append([magick, '-limit', 'memory', '768MiB', '-limit', 'map', '1GiB', '-limit', 'thread', '1', '-limit', 'time', '30', source + '[0]', '-auto-orient', '-thumbnail', f'{size}x{size}', '-quality', str(quality), out])
		for command in attempts:
			if run(command) and os.path.isfile(out) and os.path.getsize(out) > 0:
				from PIL import Image
				_save(Image.open(out), destination, size, quality)
				return True
			for name in os.listdir(folder):
				# heif-convert names its files <name>-1.jpg when the file has more pictures
				path = os.path.join(folder, name)
				if name.endswith('.jpg') and os.path.getsize(path) > 0:
					from PIL import Image
					_save(Image.open(path), destination, size, quality)
					return True
		return False
	finally:
		shutil.rmtree(folder, ignore_errors=True)


def preview(source, destination, size=480, quality=80):
	# destination.jpg of the picture; True when it was written
	if _embedded(source, destination, size, quality):
		return True
	with one_at_a_time():
		return _decoded(source, destination, size, quality)


if __name__ == '__main__':
	try:
		sys.exit(0 if preview(sys.argv[1], sys.argv[2], int(sys.argv[3]), int(sys.argv[4])) else 1)
	except Exception as e:
		print(e, file=sys.stderr)
		sys.exit(1)
