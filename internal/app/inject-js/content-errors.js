(function() {
    updateContentErrorBar();
    window.addEventListener('pageshow', function(evt) {
        // when going back to a page, the browser may show it as it was left
        if (evt.persisted) {
            updateContentErrorBar();
        }
    });
})();

function updateContentErrorBar() {
    const xhr = new XMLHttpRequest();
    xhr.open('GET', '/content-errors', false);
    xhr.send();
    if (xhr.status === 200) {
        const barEl = document.getElementById('content-error-bar');
        if (barEl) {
            barEl.remove();
        }
        renderContentErrorBar(JSON.parse(xhr.responseText));
    }
}

function renderContentErrorBar(contentErrors) {
    if (contentErrors.length) {
        stickyBars().insertAdjacentHTML('afterbegin',
            '<section id="content-error-bar" class="error-bar">' +
                '<div class="caption"><span class="title">Content Errors Found</span></div>' +
                '<div class="details"><ul></ul></div>' +
            '</section>');
        const listEl = document.getElementById('content-error-bar').getElementsByTagName('ul')[0];
        contentErrors.forEach(function(contentError) {
            const itemEl = document.createElement('li');
            // not innerHTML: errors quote the content
            itemEl.textContent = contentError;
            listEl.appendChild(itemEl);
        });
    }
}
