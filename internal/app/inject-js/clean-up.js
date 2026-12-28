const closedCleanUpKey = 'closed-clean-up';

(function() {
    updateCleanUpBar();
    window.addEventListener('pageshow', function(evt) {
        // when going back to a page, the browser may show it as it was left
        if (evt.persisted) {
            updateCleanUpBar();
        }
    });
})();

function updateCleanUpBar() {
    const xhr = new XMLHttpRequest();
    xhr.open('GET', '/clean-up', false);
    xhr.send();
    if (xhr.status === 200) {
        renderCleanUpBar(JSON.parse(xhr.responseText));
    }
}

function renderCleanUpBar(leftovers) {
    removeStickyBars('clean-up-bar');
    const dirs = leftovers.map(function(leftover) {
        return leftover.dir;
    });
    // without the ones that are gone, so that the bar shows up if they are back later
    const closedDirs = JSON.parse(sessionStorage.getItem(closedCleanUpKey) || '[]').filter(function(dir) {
        return dirs.includes(dir);
    });
    sessionStorage.setItem(closedCleanUpKey, JSON.stringify(closedDirs));
    if (closedDirs.length === dirs.length) {
        return;
    }
    const barEl = addStickyBar('error-bar clean-up-bar', 'Orphaned Media Files', function() {
        sessionStorage.setItem(closedCleanUpKey, JSON.stringify(dirs));
        barEl.remove();
    });
    addCleanUpList(barEl, 'The site can\'t be generated or deployed until the following get cleaned up:',
        leftovers.filter(function(leftover) {
            return !leftover.draft;
        }));
    addCleanUpList(barEl, 'These belong to drafts that no longer exist:',
        leftovers.filter(function(leftover) {
            return leftover.draft;
        }));
}

function addCleanUpList(barEl, hint, leftovers) {
    if (!leftovers.length) {
        return;
    }
    const listEl = addBarList(barEl, hint);
    leftovers.forEach(function(leftover) {
        const itemEl = document.createElement('li');
        itemEl.append(leftover.dir);
        addCleanUpButton(itemEl, 'review', 'Review', 'fa-eye', function() {
            reviewLeftoverMedia(leftover);
        });
        addCleanUpButton(itemEl, 'delete', 'Delete', 'fa-trash-can', function() {
            deleteLeftoverMedia(leftover);
        });
        listEl.appendChild(itemEl);
    });
}

function addCleanUpButton(itemEl, className, title, icon, onClick) {
    const buttonEl = document.createElement('button');
    buttonEl.className = className;
    buttonEl.title = title;
    buttonEl.innerHTML = '<i class="fa-solid ' + icon + '"></i>';
    buttonEl.onclick = onClick;
    itemEl.appendChild(buttonEl);
}

function leftoverMediaQuery(leftover) {
    return '?type=' + leftover.type + '&id=' + encodeURIComponent(leftover.id) + (leftover.draft ? '&draft=true' : '');
}

function reviewLeftoverMedia(leftover) {
    const xhr = new XMLHttpRequest();
    xhr.open('GET', '/clean-up/files' + leftoverMediaQuery(leftover), false);
    xhr.send();
    if (xhr.status !== 200) {
        alert('failed to load ' + leftover.dir + ': ' + xhr.responseText);
        updateCleanUpBar();
        return;
    }
    closeCleanUpPanel();
    const panelEl = document.createElement('section');
    panelEl.id = 'clean-up-panel';
    panelEl.innerHTML =
        '<section class="panel">' +
            '<header><span class="title"></span></header>' +
            '<section class="content">' +
                '<section class="media"><section class="items"></section></section>' +
                '<section class="other-files"><span class="hint">Files without a preview:</span><ul></ul></section>' +
            '</section>' +
            '<section class="admin-controls">' +
                '<button class="admin-btn close"><i class="fa-solid fa-circle-xmark"></i>Close</button>' +
                '<button class="admin-btn delete"><i class="fa-solid fa-trash-can"></i>Delete All</button>' +
            '</section>' +
        '</section>';
    panelEl.getElementsByClassName('title')[0].textContent = leftover.dir;
    const files = JSON.parse(xhr.responseText);
    const otherFiles = files.filter(function(file) {
        return file.kind === 'other';
    });
    const itemsEl = panelEl.getElementsByClassName('items')[0];
    files.forEach(function(file) {
        if (file.kind !== 'other') {
            itemsEl.appendChild(createLeftoverMediaPreview(file));
        }
    });
    const otherFilesEl = panelEl.getElementsByClassName('other-files')[0];
    otherFiles.forEach(function(file) {
        const itemEl = document.createElement('li');
        itemEl.appendChild(createLeftoverMediaLink(file, file.name));
        otherFilesEl.getElementsByTagName('ul')[0].appendChild(itemEl);
    });
    if (!otherFiles.length) {
        otherFilesEl.remove();
    }
    panelEl.getElementsByClassName('close')[0].onclick = closeCleanUpPanel;
    panelEl.getElementsByClassName('delete')[0].onclick = function() {
        deleteLeftoverMedia(leftover);
    };
    document.body.appendChild(panelEl);
}

function createLeftoverMediaPreview(file) {
    const previewEl = document.createElement('div');
    previewEl.className = file.kind;
    if (file.kind === 'video') {
        const videoEl = document.createElement('video');
        videoEl.controls = true;
        videoEl.preload = 'metadata';
        videoEl.src = file.uri;
        previewEl.appendChild(videoEl);
    } else {
        const imageEl = document.createElement('img');
        imageEl.loading = 'lazy';
        imageEl.src = file.previewUri;
        imageEl.alt = file.name;
        previewEl.appendChild(createLeftoverMediaLink(file, imageEl));
    }
    const nameEl = document.createElement('div');
    nameEl.className = 'file-name';
    nameEl.textContent = file.name;
    previewEl.appendChild(nameEl);
    return previewEl;
}

function createLeftoverMediaLink(file, content) {
    const linkEl = document.createElement('a');
    linkEl.href = file.uri;
    linkEl.target = '_blank';
    linkEl.append(content);
    return linkEl;
}

function closeCleanUpPanel() {
    const panelEl = document.getElementById('clean-up-panel');
    if (panelEl) {
        panelEl.remove();
    }
}

function deleteLeftoverMedia(leftover) {
    if (confirm('Are you sure you want to delete ' + leftover.dir + ' and all the files in it?')) {
        const xhr = new XMLHttpRequest();
        xhr.open('DELETE', '/clean-up' + leftoverMediaQuery(leftover), false);
        xhr.send();
        if (xhr.status !== 204) {
            alert('failed to delete ' + leftover.dir + ': ' + xhr.responseText);
        }
        closeCleanUpPanel();
        updateCleanUpBar();
    }
}
