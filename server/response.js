function responseForms(list, feedback, inline = false) {
    const cards = new Map();
    // Retain unfinished input in this view only, keyed by the exact form.
    // A replayed request ID with different questions must start empty.
    const drafts = new Map();
    function keyFor(request, scope) {
        return JSON.stringify([scope, request.source, request.session, request.id, request.questions]);
    }
    function remember(card) {
        if (card.accepted || card.sending || !['pending','disconnected'].includes(card.request.state)) return;
        const values = card.fields.map(({custom, options}) => ({
            text: custom?.value || '',
            selected: options.map(([input]) => input.checked)
        }));
        if (!values.some(v => v.text || v.selected.some(Boolean))) return;
        drafts.set(card.key, values);
        if (drafts.size > 32) drafts.delete(drafts.keys().next().value);
    }
    function restore(card) {
        const values = drafts.get(card.key);
        drafts.delete(card.key);
        if (!values || !['pending','disconnected'].includes(card.request.state)) return;
        card.fields.forEach(({custom, options}, index) => {
            if (custom) {
                custom.value = values[index].text;
                if (custom.value) custom.oninput?.();
            }
            options.forEach(([input], i) => { input.checked = values[index].selected[i]; });
        });
    }
    let connected = false;
    const messages = {
        pending: '', disconnected: 'Disconnected from agent. Waiting to reconnect.',
        submitting: 'Waiting for the agent to confirm…', unconfirmed: 'Delivery could not be confirmed.'
    };
    function el(tag, text = '') {
        const node = document.createElement(tag);
        node.textContent = text;
        return node;
    }

    function createCard(request) {
        const article = el('article');
        const title = el('h2', request.source + (request.permission ? ' · Permission' : ''));
        if (request.session) title.append(el('small', request.session.slice(-10)));
        article.className = 'active-question';
        const form = el('form');
        form.className = 'response';
        const fields = [];
        for (const [index, question] of request.questions.entries()) {
            const field = el('fieldset');
            field.append(el('legend', question.header && question.header !== question.text ?
                question.header + '\n' + question.text : question.text));
            const inputType = question.multiple ? 'checkbox' : 'radio';
            const options = [];
            for (const option of question.options || []) {
                const input = el('input');
                input.type = inputType;
                input.name = 'question-' + index;
                const copy = el('span', option.label);
                if (option.detail) copy.append(el('small', option.detail));
                const label = el('label');
                label.append(input, copy);
                field.append(label);
                options.push([input, option.value]);
            }
            const custom = question.custom ? el('textarea') : null;
            if (custom) {
                custom.rows = 2;
                custom.maxLength = 8000;
                custom.placeholder = options.length ? 'Other answer' : 'Your answer';
                custom.setAttribute('aria-label', custom.placeholder);
                field.append(custom);
                if (!question.multiple) {
                    custom.addEventListener('input', () => {
                        if (custom.value.trim()) for (const [input] of options) input.checked = false;
                    });
                    field.addEventListener('change', event => {
                        if (event.target.type === 'radio') custom.value = '';
                    });
                }
            }
            fields.push({id: question.id, field, options, custom});
            form.append(field);
        }
        const button = el('button', 'Send response');
        button.type = 'submit';
        button.className = 'btn-send-round session-send';
        const status = el('p');
        status.className = 'status';
        status.setAttribute('role', 'status');
        form.append(button, status);
        if (!inline) article.append(title);
        const last = fields.at(-1);
        if (last?.custom) {
            const line = el('div');
            line.className = 'input-pill-box answer-line';
            last.custom.rows = 1;
            last.custom.className = 'chat-input session-draft';
            last.custom.oninput = () => {
                last.custom.style.height = 'auto';
                last.custom.style.height = last.custom.scrollHeight + 'px';
            };
            button.title = button.textContent;
            button.replaceChildren(el('span', button.title));
            const arrow = list.getRootNode().getElementById('sendArrow');
            button.append(arrow.content.cloneNode(true));
            last.field.append(line);
            line.append(last.custom, button);
        }
        article.append(form);
        const card = {article, request, button, status, fields, sending: false, error: ''};
        form.addEventListener('submit', event => {
            event.preventDefault();
            submit(card);
        });
        return card;
    }

    function updateCard(card) {
        const disabled = !connected || card.sending || card.accepted || card.request.state !== 'pending';
        card.button.disabled = disabled;
        for (const entry of card.fields) entry.field.disabled = disabled;
        card.status.textContent = card.error || (card.sending ? 'Sending…' : messages[card.request.state]) || '';
        card.status.hidden = !card.status.textContent;
    }

    async function submit(card) {
        if (card.button.disabled) return;
        const answers = Object.create(null);
        for (const entry of card.fields) {
            const values = entry.options.filter(([input]) => input.checked).map(([, value]) => value);
            if (entry.custom?.value.trim()) values.push(entry.custom.value.trim());
            if (!values.length) {
                card.error = 'Answer each question before sending.';
                entry.field.querySelector('input, textarea')?.focus();
                updateCard(card);
                return;
            }
            answers[entry.id] = values;
        }
        const body = JSON.stringify(answers);
        if (new TextEncoder().encode(body).length > 512*1024) {
            card.error = 'Combined answers exceed 512 KiB. Shorten them before sending.';
            updateCard(card);
            return;
        }
        card.error = '';
        card.sending = true;
        updateCard(card);
        try {
            const response = await fetch('/api/requests/' + encodeURIComponent(card.request.id) + '/reply', {
                method: 'POST',
                headers: {'Content-Type': 'application/json'},
                signal: AbortSignal.timeout(20000),
                body
            });
            if (inline && !card.article.isConnected) return;
            if (response.status === 202) {
                if (cards.get(card.request.id) === card) {
                    card.accepted = true;
                    feedback.textContent = 'Response sent. Waiting for the request to close.';
                } else {
                    feedback.textContent = 'Request closed. Check the conversation for the result.';
                }
            } else {
                card.error = (await response.text()).trim();
            }
        } catch {
            card.error = 'Connection lost while sending. Check the current request.';
        } finally {
            card.sending = false;
            updateCard(card);
        }
    }

    function render(visible, online, scope) {
        connected = online;
        const active = new Map(visible.map(request => [request.id, keyFor(request, scope)]));
        for (const [id, card] of cards) {
            if (active.get(id) !== card.key) {
                if (!active.has(id)) remember(card);
                if (card.accepted || card.request.state === 'submitting' || card.sending) feedback.textContent = 'Request closed. Check the conversation for the result.';
                card.article.remove();
                cards.delete(id);
            }
        }
        for (const request of visible) {
            let card = cards.get(request.id);
            if (!card) {
                card = createCard(request);
                cards.set(request.id, card);
                const next = request.permission && list.querySelector?.('article:not([data-permission])');
                if (request.permission) card.article.setAttribute('data-permission','');
                if (next) list.insertBefore(card.article,next);
                else list.append(card.article);
                card.key = active.get(request.id);
                restore(card);
            }
            if (card.request.state !== request.state) {
                card.error = '';
                if (request.state === 'pending' && card.request.state === 'submitting') card.accepted = false;
            }
            card.request = request;
            updateCard(card);
        }
    }
    return render;
}
