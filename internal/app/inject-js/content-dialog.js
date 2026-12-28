// onSubmit returns what went wrong, if anything: the dialog says so, and stays open with everything still filled in.
function showContentDialog({title, idLabel, id, locked, draftText, submitLabel, onSubmit}) {
    const dialogEl = document.createElement('dialog');
    dialogEl.id = 'content-dialog';
    dialogEl.innerHTML =
        '<form>' +
            '<header><span class="title"></span></header>' +
            '<section class="content">' +
                '<div class="content-id"><label for="content-dialog-id"></label></div>' +
                '<div class="as-draft">' +
                    '<label><input type="checkbox">Create as a draft</label>' +
                    '<div class="hint"></div>' +
                '</div>' +
                '<div class="error" role="alert"></div>' +
            '</section>' +
            '<section class="admin-controls">' +
                '<button type="button" class="admin-btn cancel">Cancel</button>' +
                '<button type="submit" class="admin-btn submit"></button>' +
            '</section>' +
        '</form>';
    // not innerHTML: IDs and errors are the user's text
    dialogEl.getElementsByClassName('title')[0].textContent = title;
    dialogEl.querySelector('.content-id label').textContent = idLabel + ':';
    const submitEl = dialogEl.getElementsByClassName('submit')[0];
    submitEl.textContent = submitLabel;
    const errorEl = dialogEl.getElementsByClassName('error')[0];
    const draftEl = dialogEl.getElementsByClassName('as-draft')[0];
    const draftCheckboxEl = draftEl.getElementsByTagName('input')[0];
    if (draftText) {
        draftEl.getElementsByClassName('hint')[0].textContent = draftText;
    } else {
        draftEl.remove();
    }

    const idEl = dialogEl.getElementsByClassName('content-id')[0];
    const inputEl = document.createElement('input');
    inputEl.type = 'text';
    inputEl.id = 'content-dialog-id';
    inputEl.value = id;
    inputEl.autocomplete = 'off';
    inputEl.spellcheck = false;
    if (locked) {
        const lockedEl = document.createElement('span');
        lockedEl.className = 'locked-id';
        lockedEl.textContent = id;
        const changeEl = document.createElement('button');
        changeEl.type = 'button';
        changeEl.className = 'admin-btn change-id';
        changeEl.textContent = 'Change ID';
        changeEl.onclick = function() {
            lockedEl.replaceWith(inputEl);
            changeEl.remove();
            inputEl.focus();
        };
        idEl.append(lockedEl, changeEl);
    } else {
        idEl.append(inputEl);
    }

    dialogEl.getElementsByTagName('form')[0].onsubmit = function(evt) {
        evt.preventDefault();
        const newId = inputEl.value.trim();
        // as an ID is optional when publishing, the server would use the old one
        const error = newId ? onSubmit(newId, draftCheckboxEl.checked) : idLabel + ' is required';
        errorEl.textContent = error || '';
        if (!error) {
            dialogEl.close();
        }
    };
    dialogEl.getElementsByClassName('cancel')[0].onclick = function() {
        dialogEl.close();
    };
    dialogEl.onclose = function() {
        dialogEl.remove();
    };
    document.body.appendChild(dialogEl);
    dialogEl.showModal();
    (locked ? submitEl : inputEl).focus();
}
