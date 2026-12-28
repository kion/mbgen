const supportedMediaFileExt = ['.jpg', '.jpeg', '.png', '.gif', '.mp4', '.mkv', '.mov'];
const supportedMediaFileExtStr = supportedMediaFileExt.join(',');
const deployCommandAvailable = ":@@@:deploy-command-available:@@@:" === "true";
const contentErrorStatusCode = 422;
const linkedStatusCode = 409;

onStateIconClick = function(entryType, entryId, draft) {
    if (draft) {
        adminPublish(entryType, entryId);
    } else {
        adminUnpublish(entryType, entryId);
    }
};

(function() {
    renderAdmin();
})();

function renderAdmin() {
    const uri = location.pathname;
    const home = uri === '/' || uri === '/index.html';
    const archive = !home && uri === '/archive/';
    const tags = !home && !archive && uri === '/tags/';
    renderAdminButtons();
    if (!archive && !tags) {
        const mainEl = document.getElementsByTagName('main')[0];
        const contentEntryEls = mainEl.getElementsByClassName('content-entry');
        if (contentEntryEls.length) {
            for (let i = 0; i < contentEntryEls.length; i++) {
                const contentEntryEl = contentEntryEls[i];
                const entryType = contentEntryEl.getAttribute('data-type');
                const entryId = contentEntryEl.getAttribute('id');
                renderContentEntryAdminLinks(entryType, entryId, contentEntryEl);
            }
        }
    }
}

function renderAdminButtons() {
    if (!document.getElementById('admin-shared-media')) {
        pageControls().innerHTML =
            (deployCommandAvailable
                ? '<button class="admin-btn" id="admin-deploy"><i class="fa-solid fa-upload"></i>Deploy</button>'
                : '') +
            '<button class="admin-btn" id="admin-shared-media"><i class="fa-solid fa-images"></i>Shared Media</button>' +
            '<button class="admin-btn" id="admin-create-page"><i class="fa-solid fa-square-plus"></i>Create New Page</button>' +
            '<button class="admin-btn" id="admin-create-post"><i class="fa-solid fa-calendar-plus"></i>Create New Post</button>';
        renderViewSwitch();
        const adminSharedMediaBtn = document.getElementById('admin-shared-media');
        adminSharedMediaBtn.onclick = function() {
            adminSharedMedia();
        }
        const adminCreatePageBtn = document.getElementById('admin-create-page');
        adminCreatePageBtn.onclick = function() {
            adminCreate('page');
        }
        const adminCreatePostBtn = document.getElementById('admin-create-post');
        adminCreatePostBtn.onclick = function() {
            adminCreate('post');
        }
        if (deployCommandAvailable) {
            const adminDeployBtn = document.getElementById('admin-deploy');
            adminDeployBtn.onclick = function() {
                adminDeploy(
                    function(){
                        adminDeployBtn.disabled = true;
                        adminDeployBtn.innerHTML = '<i class="fa-solid fa-spinner fa-spin"></i>Deploying...';
                    },
                    function(){
                        adminDeployBtn.disabled = false;
                        adminDeployBtn.innerHTML = '<i class="fa-solid fa-upload"></i>Deploy';
                    }
                );
            }
        }
    }
}

function renderContentEntryAdminLinks(entryType, entryId, contentEntryEl) {
    const linksEl = ensureContentEntryLinksEl(contentEntryEl);
    if (linksEl.getElementsByClassName('admin-edit').length === 0) {
        // render admin links only if there are no admin links already
        const adminEditHtml = '<a class="admin-link admin-edit"><i class="fa-solid fa-edit"></i></a>'
        const adminMediaHtml = '<a class="admin-link admin-media"><i class="fa-solid fa-images"></i></a>'
        const adminDeleteHtml = '<a class="admin-link admin-delete"><i class="fa-solid fa-trash-can"></i></a>'
        linksEl.innerHTML += adminEditHtml + adminMediaHtml + adminDeleteHtml;
    }
    registerAdminEventHandlers(entryType, entryId, contentEntryEl);
}

function registerAdminEventHandlers(entryType, entryId, contentEntryEl) {
    renderStateIcon(contentEntryEl);
    showAdminControls(contentEntryEl);
    const adminEditEl = contentEntryEl.getElementsByClassName('admin-edit')[0];
    adminEditEl.onclick = function() {
        hideAdminControls(contentEntryEl);
        adminEdit(entryType, entryId, contentEntryEl);
    }
    const adminDeleteEl = contentEntryEl.getElementsByClassName('admin-delete')[0];
    adminDeleteEl.onclick = function() {
        adminDelete(entryType, entryId, contentEntryEl);
    }
    const adminMediaEl = contentEntryEl.getElementsByClassName('admin-media')[0];
    adminMediaEl.onclick = function() {
        hideAdminControls(contentEntryEl);
        adminMedia(entryType, entryId, contentEntryEl);
    }
}

function adminCreate(entryType) {
    const name = entryTypeName(entryType);
    showContentDialog({
        title: 'Create New ' + name,
        idLabel: name + ' ID',
        id: '',
        draftText: 'Drafts aren\'t deployed. Publishing a draft later turns it into a regular ' + entryType + '. ' +
            'Without this option, it\'s a regular ' + entryType + ' right away.',
        submitLabel: 'Create',
        onSubmit: function(entryId, draft) {
            const xhr = new XMLHttpRequest();
            xhr.open('POST', '/admin-create?type=' + entryType + '&id=' + encodeURIComponent(entryId) + (draft ? '&draft=true' : ''), false);
            xhr.send();
            if (xhr.status === 201) {
                location.href = xhr.getResponseHeader('Location');
                return;
            }
            updateBars();
            return xhr.responseText || 'failed to create ' + entryType;
        },
    });
}

function adminPublish(entryType, entryId) {
    showContentDialog({
        title: 'Publish Draft',
        idLabel: entryTypeName(entryType) + ' ID',
        id: entryId,
        locked: true,
        submitLabel: 'Publish',
        onSubmit: function(newId) {
            const xhr = new XMLHttpRequest();
            xhr.open('POST', '/admin-publish?type=' + entryType + '&id=' + encodeURIComponent(entryId) + '&newId=' + encodeURIComponent(newId), false);
            xhr.send();
            if (xhr.status === 200) {
                const changes = JSON.parse(xhr.responseText);
                addNewIdChanges(changes);
                location.href = changes.url;
                return;
            }
            updateBars();
            return xhr.responseText || 'failed to publish ' + entryType + '/' + entryId;
        },
    });
}

function adminUnpublish(entryType, entryId) {
    const typeIdPath = entryType + '/' + entryId;
    if (confirm('Unpublish ' + entryId + '? It becomes a draft, and disappears from the live site with the next deploy.')) {
        const xhr = new XMLHttpRequest();
        xhr.open('POST', '/admin-unpublish?type=' + entryType + '&id=' + encodeURIComponent(entryId), false);
        xhr.send();
        if (xhr.status === 204) {
            location.href = '/' + typeIdPath + '.html';
            return;
        }
        updateBars();
        if (!showLinkedContentBar(xhr, typeIdPath, 'unpublished')) {
            alert('failed to unpublish: ' + xhr.responseText);
            console.error('failed to unpublish ' + typeIdPath + ': ' + xhr.responseText);
        }
    }
}

// Returns false if it was refused for another reason than links to it.
function showLinkedContentBar(xhr, typeIdPath, action) {
    const contentType = xhr.getResponseHeader('Content-Type') || '';
    if (xhr.status !== linkedStatusCode || !contentType.startsWith('application/json')) {
        return false;
    }
    showLinkBar(action + ' ' + typeIdPath, typeIdPath + ' was not ' + action, [
        {hint: 'Change or remove the links to it first:', links: JSON.parse(xhr.responseText)},
    ]);
    return true;
}

function entryTypeName(entryType) {
    return entryType === 'page' ? 'Page' : 'Post';
}

function adminEdit(entryType, entryId, contentEntryEl) {
    const typeIdPath = entryType + '/' + entryId;
    const entryTypeId = entryType + '--' + entryId;
    const entryEditElId = 'admin-edit-' + entryTypeId;
    if (!document.getElementById(entryEditElId)) {
        const xhr = new XMLHttpRequest();
        xhr.open('GET', '/admin-edit?type=' + entryType + '&id=' + encodeURIComponent(entryId), false);
        xhr.send();
        if (xhr.readyState === XMLHttpRequest.DONE) {
            if (xhr.status === 200) {
                const originalContent = contentEntryEl.outerHTML;
                const contentEl = contentEntryEl.getElementsByClassName('content')[0];
                contentEl.innerHTML =
                    '<section class="admin-edit">' +
                        '<textarea id="' + entryEditElId + '"></textarea>' +
                        '<section class="admin-controls">' +
                            '<button class="admin-btn" id="' + entryEditElId + '-close"><i class="fa-solid fa-circle-xmark"></i>Close / Discard Changes</button>' +
                            '<button class="admin-btn" id="' + entryEditElId + '-save"><i class="fa-solid fa-save"></i>Save Changes</button>' +
                        '</section>' +
                    '</section>';
                const contentEditor = new EasyMDE({
                    element: document.getElementById(entryEditElId),
                    blockStyles: {
                        bold: "**",
                        italic: "_",
                        code: "```",
                    },
                    toolbar: false,
                    indentWithTabs: false,
                    status: false,
                    spellChecker: false,
                    autoDownloadFontAwesome: false,
                    autofocus: true,
                    initialValue: xhr.responseText.replace(/^(---\n.*)\n---/gm, '$1\n\n---'),
                });
                contentEditor.codemirror.setCursor(contentEditor.codemirror.lineCount(), 0);
                const entryEditSaveEl = document.getElementById(entryEditElId + '-save');
                entryEditSaveEl.onclick = function() {
                    const xhr = new XMLHttpRequest();
                    xhr.open('POST', '/admin-edit?type=' + entryType + '&id=' + encodeURIComponent(entryId), false);
                    xhr.setRequestHeader('Content-Type', 'text/markdown');
                    xhr.send(contentEditor.value());
                    if (xhr.readyState === XMLHttpRequest.DONE) {
                        updateBars();
                        if (xhr.status === 200) {
                            contentEntryEl.outerHTML = xhr.responseText;
                            contentEntryEl = document.getElementById(entryId);
                            if (location.pathname !== '/' + typeIdPath + '.html') {
                                const ceHeaderEl = ensureContentEntryHeaderEl(contentEntryEl);
                                ceHeaderEl.innerHTML += '<span class="links"><a href="/' + typeIdPath + '.html" class="permalink"><i class="fa-solid fa-link"></i></a></span>';
                            }
                            renderContentEntryAdminLinks(entryType, entryId, contentEntryEl);
                        } else if (xhr.status === contentErrorStatusCode) {
                            // the text is saved, so it's not a failure
                            alert(xhr.responseText);
                        } else {
                            alert('failed to save content: ' + xhr.responseText);
                            console.error('failed to save content for ' + typeIdPath + ': ' + xhr.responseText);
                        }
                    }
                }
                const entryEditCloseEl = document.getElementById(entryEditElId + '-close');
                entryEditCloseEl.onclick = function() {
                    contentEntryEl.outerHTML = originalContent;
                    contentEntryEl = document.getElementById(entryId);
                    registerAdminEventHandlers(entryType, entryId, contentEntryEl);
                }
            } else {
                alert('failed to load content: ' + xhr.responseText);
                console.error('failed to load content for ' + typeIdPath + ': ' + xhr.responseText);
            }
        }
    }
}

function adminDelete(entryType, entryId, contentEntryEl) {
    const typeIdPath = entryType + '/' + entryId;
    if (confirm('Are you sure you want to delete ' + typeIdPath + '?')) {
        const xhr = new XMLHttpRequest();
        xhr.open('POST', '/admin-delete?type=' + entryType + '&id=' + encodeURIComponent(entryId), false);
        xhr.send();
        if (xhr.readyState === XMLHttpRequest.DONE) {
            updateBars();
            const contentErrors = xhr.status === contentErrorStatusCode;
            if (contentErrors) {
                alert(xhr.responseText);
            }
            if (xhr.status === 204 || contentErrors) {
                if (location.pathname === '/' + typeIdPath + '.html') {
                    location.href = '/';
                } else {
                    contentEntryEl.remove();
                    updateDrafts();
                }
            } else if (!showLinkedContentBar(xhr, typeIdPath, 'deleted')) {
                alert('failed to delete: ' + xhr.responseText);
                console.error('failed to delete ' + typeIdPath + ': ' + xhr.responseText);
            }
        }
    }
}

function adminMedia(entryType, entryId, contentEntryEl) {
    const typeIdPath = entryType + '/' + entryId;
    const entryTypeId = entryType + '--' + entryId;
    const entryMediaElId = 'admin-media-' + entryTypeId;
    if (!document.getElementById(entryMediaElId)) {
        const xhr = new XMLHttpRequest();
        xhr.open('GET', '/admin-media?type='+ entryType + '&id=' + encodeURIComponent(entryId), false);
        xhr.send();
        if (xhr.readyState === XMLHttpRequest.DONE) {
            if (xhr.status === 200) {
                const contentEl = contentEntryEl.getElementsByClassName('content')[0];
                contentEl.innerHTML =
                    '<section class="admin-media">' +
                        '<section id="' + entryMediaElId + '"></section>' +
                        '<form enctype="multipart/form-data" id="' + entryMediaElId + '-upload-form">' +
                            '<input type="file" multiple accept="' + supportedMediaFileExtStr + '" name="admin-media-upload-files" id="' + entryMediaElId + '-upload-file" style="display:none">' +
                        '</form>' +
                        '<section class="admin-controls">' +
                            '<button id="' + entryMediaElId + '-add" class="admin-btn"><i class="fa-solid fa-folder-plus"></i>Add Media</button>' +
                            '<button id="' + entryMediaElId + '-close" class="admin-btn"><i class="fa-solid fa-circle-xmark"></i>Close</button>' +
                        '</section>' +
                    '</section>';
                let mediaEditorEl = document.getElementById(entryMediaElId);
                const hasMedia = xhr.responseText && xhr.responseText.trim() !== '';
                const dropZoneHtml =
                    '<div class="admin-media-drop-zone' + (hasMedia ? ' compact' : '') + '" id="' + entryMediaElId + '-drop-zone">' +
                        (!hasMedia ? '<div class="no-media">No Media</div>' : '') +
                        '<div class="drop-hint">Drag-&-Drop Media Files Here</div>' +
                    '</div>';
                mediaEditorEl.outerHTML = (hasMedia ? xhr.responseText : '') + dropZoneHtml;
                const handleMediaFormData = function(entryType, entryId, mediaUploadFormData) {
                    uploadMediaFormData('/admin-media?type=' + entryType + '&id=' + encodeURIComponent(entryId), mediaUploadFormData,
                        function(responseText){
                            mediaEditorEl = contentEl.getElementsByClassName('admin-media')[0];
                            mediaEditorEl.outerHTML = responseText;
                            adminMedia(entryType, entryId, contentEntryEl);
                        },
                        function(responseText){
                            alert('failed to upload media');
                            console.error('failed to upload media for ' + typeIdPath + ': ' + responseText);
                        }
                    );
                }
                const entryMediaUploadFile = document.getElementById(entryMediaElId + '-upload-file');
                entryMediaUploadFile.onchange = function() {
                    const mediaUploadForm = document.getElementById(entryMediaElId + '-upload-form');
                    const mediaUploadFormData = new FormData(mediaUploadForm);
                    handleMediaFormData(entryType, entryId, mediaUploadFormData);
                }
                const entryMediaAddEl = document.getElementById(entryMediaElId + '-add');
                entryMediaAddEl.onclick = function() {
                    entryMediaUploadFile.click();
                }
                const dropZoneEl = document.getElementById(entryMediaElId + '-drop-zone');
                dropZoneEl.ondragover = function(ev) {
                    ev.preventDefault();
                }
                dropZoneEl.ondrop = function(ev) {
                    ev.preventDefault();
                    const files = ev.dataTransfer.files;
                    for (let i = 0; i < files.length; i++) {
                        const file = files[i];
                        if (supportedMediaFileExt.includes(file.name.substring(file.name.lastIndexOf('.')).toLowerCase())) {
                            const mediaUploadForm = document.getElementById(entryMediaElId + '-upload-form');
                            const mediaUploadFormData = new FormData(mediaUploadForm);
                            mediaUploadFormData.append('admin-media-upload-files', file);
                            handleMediaFormData(entryType, entryId, mediaUploadFormData);
                        }
                    }
                }
                mediaEditorEl = contentEl.getElementsByClassName('admin-media')[0];
                const imageEls = mediaEditorEl.getElementsByClassName('image');
                const videoEls = mediaEditorEl.getElementsByClassName('video');
                const mediaEls = [...imageEls, ...videoEls];
                for (let i = 0; i < mediaEls.length; i++) {
                    const mediaEl = mediaEls[i];
                    const fileName = mediaEl.classList.contains('video')
                        ? mediaEl.getElementsByTagName('video')[0].getAttribute('src').split('/').pop()
                        : mediaEl.getElementsByTagName('a')[0].getAttribute('href').split('/').pop();
                    mediaEl.innerHTML +=
                        '<span class="admin-media-controls">' +
                            '<span class="admin-media-file-name">' + fileName + '</span>' +
                            '<span class="admin-media-delete" data-fn="' + fileName + '">' +
                                '<i class="fa-solid fa-trash-can"></i>' +
                            '</span>' +
                        '</span>';
                    const mediaDeleteEl = mediaEl.getElementsByClassName('admin-media-delete')[0];
                    mediaDeleteEl.onclick = function() {
                        if (confirm('Are you sure you want to delete ' + entryId + '/' + fileName + '?')) {
                            const xhr = new XMLHttpRequest();
                            xhr.open('DELETE', '/admin-media?type='+ entryType + '&id=' + encodeURIComponent(entryId) + '&fileName=' + encodeURIComponent(fileName), false);
                            xhr.send();
                            if (xhr.readyState === XMLHttpRequest.DONE) {
                                updateBars();
                                if (xhr.status === 205) {
                                    mediaEditorEl.outerHTML = xhr.responseText;
                                    adminMedia(entryType, entryId, contentEntryEl);
                                } else {
                                    alert('failed to delete media: ' + xhr.responseText);
                                    console.error('failed to delete media for ' + typeIdPath + ': ' + xhr.responseText);
                                }
                            }
                        }
                    }
                }
                const entryMediaCloseEl = document.getElementById(entryMediaElId + '-close');
                entryMediaCloseEl.onclick = function() {
                    const xhr = new XMLHttpRequest();
                    xhr.open('GET', '/' + typeIdPath + '.html', false);
                    xhr.send();
                    if (xhr.readyState === XMLHttpRequest.DONE) {
                        if (xhr.status === 200) {
                            const lDoc = document.implementation.createHTMLDocument();
                            lDoc.documentElement.innerHTML = xhr.responseText;
                            const lMainEl = lDoc.getElementsByTagName('main')[0];
                            const lContentEl = lMainEl.getElementsByClassName('content')[0];
                            const contentEl = contentEntryEl.getElementsByClassName('content')[0];
                            contentEl.outerHTML = lContentEl.outerHTML;
                            contentEntryEl = document.getElementById(entryId);
                            registerAdminEventHandlers(entryType, entryId, contentEntryEl);
                        } else {
                            console.error('failed to reload content for: ' + typeIdPath);
                        }
                    }
                }
            } else {
                alert('failed to load media: ' + xhr.responseText);
                console.error('failed to load media for ' + typeIdPath + ': ' + xhr.responseText);
            }
        }
    }
}

function adminSharedMedia() {
    const panelId = 'admin-shared-media-panel';
    const existingPanel = document.getElementById(panelId);
    if (existingPanel) {
        existingPanel.remove();
    }
    const xhr = new XMLHttpRequest();
    xhr.open('GET', '/admin-media?type=shared', false);
    xhr.send();
    if (xhr.readyState === XMLHttpRequest.DONE) {
        if (xhr.status === 200) {
            const headerEl = document.getElementsByTagName('header')[0];
            const adminCreateEl = headerEl.parentElement.getElementsByClassName('admin-create')[0];
            const hasMedia = xhr.responseText && xhr.responseText.trim() !== '';
            const panelHtml =
                '<section id="' + panelId + '">' +
                    '<header><span class="title">Shared Media</span></header>' +
                    '<div class="content">' +
                        '<section class="admin-media">' +
                            '<section id="' + panelId + '-media"></section>' +
                            '<form enctype="multipart/form-data" id="' + panelId + '-upload-form">' +
                                '<input type="file" multiple accept="' + supportedMediaFileExtStr + '" name="admin-media-upload-files" id="' + panelId + '-upload-file" style="display:none">' +
                            '</form>' +
                            '<section class="admin-controls">' +
                                '<button id="' + panelId + '-add" class="admin-btn"><i class="fa-solid fa-folder-plus"></i>Add Shared Media</button>' +
                                '<button id="' + panelId + '-close" class="admin-btn"><i class="fa-solid fa-circle-xmark"></i>Close</button>' +
                            '</section>' +
                        '</section>' +
                    '</div>' +
                '</section>';
            adminCreateEl.insertAdjacentHTML('afterend', panelHtml);
            let mediaEl = document.getElementById(panelId + '-media');
            const dropZoneHtml =
                '<div class="admin-media-drop-zone' + (hasMedia ? ' compact' : '') + '" id="' + panelId + '-drop-zone">' +
                    (!hasMedia ? '<div class="no-media">No Media</div>' : '') +
                    '<div class="drop-hint">Drag-&-Drop Media Files Here</div>' +
                '</div>';
            mediaEl.innerHTML = hasMedia ? xhr.responseText : '';
            mediaEl.insertAdjacentHTML('afterend', dropZoneHtml);
            const refreshPanel = function() {
                adminSharedMedia();
            };
            const handleSharedMediaFormData = function(mediaUploadFormData) {
                uploadMediaFormData('/admin-media?type=shared', mediaUploadFormData,
                    function(){ refreshPanel(); },
                    function(responseText){
                        alert('failed to upload shared media');
                        console.error('failed to upload shared media: ' + responseText);
                    }
                );
            };
            const uploadFileEl = document.getElementById(panelId + '-upload-file');
            uploadFileEl.onchange = function() {
                const uploadForm = document.getElementById(panelId + '-upload-form');
                handleSharedMediaFormData(new FormData(uploadForm));
            };
            const addBtn = document.getElementById(panelId + '-add');
            addBtn.onclick = function() {
                uploadFileEl.click();
            };
            const dropZoneEl = document.getElementById(panelId + '-drop-zone');
            dropZoneEl.ondragover = function(ev) {
                ev.preventDefault();
            };
            dropZoneEl.ondrop = function(ev) {
                ev.preventDefault();
                const files = ev.dataTransfer.files;
                for (let i = 0; i < files.length; i++) {
                    const file = files[i];
                    if (supportedMediaFileExt.includes(file.name.substring(file.name.lastIndexOf('.')).toLowerCase())) {
                        const uploadForm = document.getElementById(panelId + '-upload-form');
                        const fd = new FormData(uploadForm);
                        fd.append('admin-media-upload-files', file);
                        handleSharedMediaFormData(fd);
                    }
                }
            };
            const currentPanelEl = document.getElementById(panelId);
            const imageEls = currentPanelEl.getElementsByClassName('image');
            const videoEls = currentPanelEl.getElementsByClassName('video');
            const mediaEls = [...imageEls, ...videoEls];
            for (let i = 0; i < mediaEls.length; i++) {
                const mediaEl = mediaEls[i];
                const fileName = mediaEl.classList.contains('video')
                    ? mediaEl.getElementsByTagName('video')[0].getAttribute('src').split('/').pop()
                    : mediaEl.getElementsByTagName('a')[0].getAttribute('href').split('/').pop();
                mediaEl.innerHTML +=
                    '<span class="admin-media-controls">' +
                        '<span class="admin-media-file-name">' + fileName + '</span>' +
                        '<span class="admin-media-delete" data-fn="' + fileName + '">' +
                            '<i class="fa-solid fa-trash-can"></i>' +
                        '</span>' +
                    '</span>';
                const deleteEl = mediaEl.getElementsByClassName('admin-media-delete')[0];
                deleteEl.onclick = function() {
                    if (confirm('Are you sure you want to delete shared/' + fileName + '?')) {
                        const delXhr = new XMLHttpRequest();
                        delXhr.open('DELETE', '/admin-media?type=shared&fileName=' + encodeURIComponent(fileName), false);
                        delXhr.send();
                        if (delXhr.readyState === XMLHttpRequest.DONE) {
                            if (delXhr.status === 205) {
                                refreshPanel();
                            } else {
                                alert('failed to delete shared media: ' + delXhr.responseText);
                                console.error('failed to delete shared media ' + fileName + ': ' + delXhr.responseText);
                            }
                        }
                    }
                };
            }
            document.getElementById(panelId + '-close').onclick = function() {
                document.getElementById(panelId).remove();
                document.body.classList.remove('admin-shared-media-open');
            };
            document.body.classList.add('admin-shared-media-open');
        } else {
            const errMsg = 'failed to load shared media: ' + xhr.responseText;
            alert(errMsg);
            console.error(errMsg);
        }
    }
}

function uploadMediaFormData(url, mediaUploadFormData, successCallbackFn, failureCallbackFn) {
    const xhr = new XMLHttpRequest();
    xhr.open('POST', url, false);
    xhr.send(mediaUploadFormData);
    if (xhr.readyState === XMLHttpRequest.DONE) {
        updateBars();
        if (xhr.status === 201) {
            successCallbackFn(xhr.responseText);
        } else {
            failureCallbackFn(xhr.responseText);
        }
    }
}

function adminDeploy(beforeFn, afterFn) {
    if (beforeFn && typeof beforeFn === 'function') {
        beforeFn();
    }
    new Promise((resolve, reject) => {
        const xhr = new XMLHttpRequest();
        xhr.open('POST', '/admin-deploy', true);
        xhr.onload = function() {
            updateBars();
            if (xhr.status === 200) {
                resolve('deployment successful');
            } else {
                reject('deployment failed: ' + xhr.responseText);
            }
        };
        xhr.onerror = function() {
            reject('failed to invoke deploy command: ' + xhr.responseText);
        };
        xhr.send();
    })
        .then(message => {
            alert(message);
        })
        .catch(error => {
            alert(error);
        })
        .finally(() => {
            if (afterFn && typeof afterFn === 'function') {
                afterFn();
            }
        });
}

function hideAdminControls(contentEntryEl) {
    const adminLinkEls = contentEntryEl.getElementsByClassName('admin-link');
    for (let i = 0; i < adminLinkEls.length; i++) {
        adminLinkEls[i].style.display = 'none';
    }
}

function showAdminControls(contentEntryEl) {
    const adminLinkEls = contentEntryEl.getElementsByClassName('admin-link');
    for (let i = 0; i < adminLinkEls.length; i++) {
        adminLinkEls[i].style.display = 'inline-block';
    }
}
