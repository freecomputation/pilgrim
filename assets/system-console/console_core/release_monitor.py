"""Read public release metadata only. This module never fetches or executes assets."""

import json
import re
import urllib.error
import urllib.request

from tuning import unique

REPOSITORY = 'freecomputation/trinity'
ENDPOINT = 'https://api.github.com/repos/' + REPOSITORY + '/releases/latest'
LIMIT = 256 * 1024


def version(tag):
    if not isinstance(tag, str) or not re.fullmatch(
            r'v(?:0|[1-9][0-9]{0,5})\.(?:0|[1-9][0-9]{0,5})(?:\.(?:0|[1-9][0-9]{0,5}))?', tag):
        raise ValueError('unrecognized stable release tag')
    parts = [int(piece) for piece in tag[1:].split('.')]
    return tuple(parts + [0] * (3 - len(parts)))


def describe(data, installed=None):
    """A listing can identify a candidate. It cannot establish update authority."""
    if (not isinstance(data, dict) or data.get('draft') is not False
            or data.get('prerelease') is not False or not isinstance(data.get('assets'), list)):
        raise ValueError('expected a published release')
    tag = data.get('tag_name')
    current = version(tag)
    expected = 'https://github.com/' + REPOSITORY + '/releases/tag/' + tag
    if data.get('html_url') != expected:
        raise ValueError('unexpected project or release')
    package = 'trinity-workstation_' + tag[1:] + '_amd64.deb'
    matches = [a for a in data['assets'] if isinstance(a, dict) and a.get('name') == package]
    if len(matches) != 1 or matches[0].get('state') != 'uploaded':
        state = 'incomplete'
    elif installed is None:
        state = 'preview'
    elif current > version(installed):
        state = 'newer'
    elif current < version(installed):
        state = 'older'
    else:
        state = 'same'
    return {'release': tag, 'status': state, 'installable': False, 'project': REPOSITORY}


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def lookup(installed=None):
    """Public, anonymous, explicit metadata check for the development preview."""
    request = urllib.request.Request(ENDPOINT, headers={
        'Accept': 'application/vnd.github+json', 'User-Agent': 'Trinity-release-monitor'})
    opener = urllib.request.build_opener(NoRedirect())
    try:
        with opener.open(request, timeout=8) as response:
            if response.status != 200 or response.geturl() != ENDPOINT:
                raise ValueError('unexpected release response')
            raw = response.read(LIMIT + 1)
            if len(raw) > LIMIT:
                raise ValueError('release metadata too large')
            return describe(json.loads(raw, object_pairs_hook=unique), installed)
    except urllib.error.HTTPError as error:
        try:
            if error.code == 404:
                return {'release': None, 'status': 'no public release found',
                        'installable': False, 'project': REPOSITORY}
            raise ValueError('release metadata unavailable') from None
        finally:
            error.close()


def rollout(eligible, group_size, pilot_status, release_evidence, paused):
    """Model one rollout decision as counts. Never identify or contact machines."""
    if (type(eligible) is not int or not 0 <= eligible <= 1000000000
            or type(group_size) is not int or not 1 <= group_size <= 1000000
            or pilot_status not in ('pending', 'verified', 'failed', 'unknown')
            or type(release_evidence) is not bool or type(paused) is not bool):
        raise ValueError('invalid rehearsal input')
    if not release_evidence:
        mode, target = 'hold', 0
    elif paused or pilot_status in ('failed', 'unknown'):
        mode, target = 'paused', 0
    elif not eligible:
        mode, target = 'complete', 0
    elif pilot_status == 'pending':
        mode, target = 'pilot', 1
    else:
        mode, target = 'next group', min(eligible, group_size)
    return {'simulation': True, 'stage': mode, 'next': target, 'remaining': eligible - target}
