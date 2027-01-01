const video = document.querySelector('#demo');
const watch = document.querySelector('#watch');
const label = watch.querySelector('span');

watch.hidden = false;
watch.addEventListener('click', async () => {
    if (!video.paused) {
        video.pause();
        return;
    }
    video.scrollIntoView({block: 'nearest'});
    try {
        await video.play();
    } catch {
        video.focus();
        video.closest('figure').querySelector('details').open = true;
    }
});
video.addEventListener('play', () => label.textContent = 'Pause demo');
video.addEventListener('pause', () => label.textContent = video.ended ? 'Replay demo' : 'Resume demo');
video.addEventListener('ended', () => label.textContent = 'Replay demo');

// Resolve an asset only after an explicit download click. Never inspect a
// phone's user agent to guess the architecture of the computer.
const platform = document.querySelector('#platform');
const archive = document.querySelector('#archive');
const release = document.querySelector('#release');
const releases = release.href;
platform.hidden = false;
function selectBuild() {
    release.textContent = platform.value ? 'Download archive' : 'Open latest release';
    archive.textContent = platform.value ? 'Look for _' + platform.value + '.tar.gz in the release assets.' :
        'Choose darwin for macOS or linux for Linux.';
}
platform.addEventListener('change', selectBuild);
selectBuild();
release.addEventListener('click', async event => {
    if (!platform.value || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
    event.preventDefault();
    if (platform.disabled) return;
    platform.disabled = true;
    release.setAttribute('aria-busy', 'true');
    archive.textContent = 'Finding the latest release…';
    try {
        const path = new URL(releases).pathname;
        const response = await fetch('https://api.github.com/repos' + path, {
            credentials: 'omit', referrerPolicy: 'no-referrer', signal: AbortSignal.timeout(6000)
        });
        if (!response.ok) throw Error();
        const {tag_name: tag, assets} = await response.json();
        if (!/^v\d+\.\d+\.\d+$/.test(tag)) throw Error();
        const name = 'guaita_' + tag + '_' + platform.value + '.tar.gz';
        if (!assets.some(asset => asset.name === name)) throw Error();
        archive.textContent = name;
        location.assign(releases.replace(/latest$/, 'download/') + tag + '/' + name);
    } catch {
        archive.textContent = 'Open the release and choose the file ending in _' + platform.value + '.tar.gz.';
        platform.value = '';
        release.textContent = 'Open latest release';
    } finally {
        platform.disabled = false;
        release.removeAttribute('aria-busy');
    }
});

// Both views are static samples from the same fictional session.
const viewSwitch = document.querySelector('.view-switch');
const views = viewSwitch.querySelectorAll('button');
const caption = document.querySelector('.workspace figcaption');
const chatCaption = caption.textContent;
viewSwitch.hidden = false;
for (const button of views) {
    button.addEventListener('click', () => {
        for (const view of views) {
            const active = view === button;
            view.setAttribute('aria-pressed', String(active));
            document.getElementById(view.getAttribute('aria-controls')).hidden = !active;
        }
        caption.textContent = button === views[0] ? chatCaption : 'Terminal · Check the three test results';
    });
}
