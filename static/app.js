const API_BASE = '/api';

let currentUser = localStorage.getItem('nickname') || '';
let currentSessionId = null;
let currentNoteId = null;

const LIKE_STORAGE_KEY = 'reading_club_likes';
const TOKEN_STORAGE_KEY = 'reading_club_tokens';

function getLikedNotes() {
    try {
        return JSON.parse(localStorage.getItem(LIKE_STORAGE_KEY)) || {};
    } catch {
        return {};
    }
}

function markAsLiked(noteId) {
    const liked = getLikedNotes();
    liked[noteId] = true;
    localStorage.setItem(LIKE_STORAGE_KEY, JSON.stringify(liked));
}

function isLiked(noteId) {
    const liked = getLikedNotes();
    return liked[noteId] === true;
}

function getSessionTokens() {
    try {
        return JSON.parse(localStorage.getItem(TOKEN_STORAGE_KEY)) || {};
    } catch {
        return {};
    }
}

function saveSessionToken(sessionId, token) {
    const tokens = getSessionTokens();
    tokens[sessionId] = token;
    localStorage.setItem(TOKEN_STORAGE_KEY, JSON.stringify(tokens));
}

function getSessionToken(sessionId) {
    const tokens = getSessionTokens();
    return tokens[sessionId] || '';
}

function setCurrentUser(nickname) {
    currentUser = nickname;
    localStorage.setItem('nickname', nickname);
    document.getElementById('nickname').value = nickname;
}

function showAlert(message, type = 'info') {
    const oldAlerts = document.querySelectorAll('.alert');
    oldAlerts.forEach(alert => alert.remove());

    const alert = document.createElement('div');
    alert.className = `alert alert-${type}`;
    alert.textContent = message;

    const container = document.querySelector('.container');
    container.insertBefore(alert, container.firstChild);

    setTimeout(() => alert.remove(), 3000);
}

async function apiRequest(url, method, body = null) {
    const options = {
        method,
        headers: {
            'Content-Type': 'application/json',
        },
    };

    if (body) {
        options.body = JSON.stringify(body);
    }

    try {
        const res = await fetch(API_BASE + url, options);
        const data = await res.json();

        if (!res.ok) {
            throw new Error(data.error || '请求失败');
        }

        return data;
    } catch (err) {
        showAlert(err.message, 'error');
        throw err;
    }
}

document.addEventListener('DOMContentLoaded', () => {
    if (currentUser) {
        document.getElementById('nickname').value = currentUser;
    }

    initTabs();
    loadSessions();
    loadSessionSelects();

    document.getElementById('saveNickname').addEventListener('click', () => {
        const nickname = document.getElementById('nickname').value.trim();
        if (!nickname) {
            showAlert('请输入昵称', 'error');
            return;
        }
        setCurrentUser(nickname);
        showAlert('昵称已保存', 'success');
        loadNotes();
    });

    document.getElementById('sessionForm').addEventListener('submit', async (e) => {
        e.preventDefault();

        if (!currentUser) {
            showAlert('请先设置昵称', 'error');
            return;
        }

        const formData = new FormData(e.target);
        const sessionData = {
            session_num: formData.get('session_num'),
            book_title: formData.get('book_title'),
            host: formData.get('host'),
            start_date: formData.get('start_date'),
            end_date: formData.get('end_date'),
        };

        try {
            const session = await apiRequest('/sessions', 'POST', sessionData);
            saveSessionToken(session.id, session.admin_token);
            showAlert('期数创建成功！管理Token已保存，请妥善保管。', 'success');
            e.target.reset();
            loadSessions();
            loadSessionSelects();
        } catch (err) {}
    });

    document.getElementById('noteForm').addEventListener('submit', async (e) => {
        e.preventDefault();

        if (!currentUser) {
            showAlert('请先设置昵称', 'error');
            return;
        }

        if (!currentSessionId) {
            showAlert('请先选择期数', 'error');
            return;
        }

        const content = e.target.content.value.trim();
        if (!content) {
            showAlert('请输入笔记内容', 'error');
            return;
        }

        try {
            await apiRequest('/notes', 'POST', {
                session_id: currentSessionId,
                nickname: currentUser,
                content,
            });
            showAlert('笔记提交成功', 'success');
            e.target.reset();
            loadNotes();
        } catch (err) {}
    });

    document.getElementById('commentForm').addEventListener('submit', async (e) => {
        e.preventDefault();

        if (!currentUser) {
            showAlert('请先设置昵称', 'error');
            return;
        }

        const content = document.getElementById('commentContent').value.trim();
        if (!content) {
            showAlert('请输入评论内容', 'error');
            return;
        }

        try {
            await apiRequest('/comments', 'POST', {
                note_id: currentNoteId,
                nickname: currentUser,
                content,
            });
            showAlert('评论发表成功', 'success');
            document.getElementById('commentContent').value = '';
            loadComments(currentNoteId);
        } catch (err) {}
    });

    document.getElementById('sessionSelect').addEventListener('change', (e) => {
        currentSessionId = parseInt(e.target.value) || null;
        loadNotes();
    });

    document.getElementById('statsSessionSelect').addEventListener('change', (e) => {
        const sessionId = parseInt(e.target.value) || null;
        if (sessionId) {
            loadStats(sessionId);
        } else {
            document.getElementById('statsContent').innerHTML = '';
        }
    });

    document.querySelector('.close').addEventListener('click', () => {
        document.getElementById('commentsModal').style.display = 'none';
    });

    document.getElementById('commentsModal').addEventListener('click', (e) => {
        if (e.target.id === 'commentsModal') {
            document.getElementById('commentsModal').style.display = 'none';
        }
    });
});

function initTabs() {
    const tabBtns = document.querySelectorAll('.tab-btn');
    const tabContents = document.querySelectorAll('.tab-content');

    tabBtns.forEach(btn => {
        btn.addEventListener('click', () => {
            const tabName = btn.dataset.tab;

            tabBtns.forEach(b => b.classList.remove('active'));
            tabContents.forEach(c => c.classList.remove('active'));

            btn.classList.add('active');
            document.getElementById(`${tabName}-tab`).classList.add('active');
        });
    });
}

async function loadSessions() {
    try {
        const sessions = await apiRequest('/sessions', 'GET');
        const container = document.getElementById('sessionsList');

        if (sessions.length === 0) {
            container.innerHTML = '<p style="color: #999; text-align: center; padding: 20px;">暂无期数，创建第一个吧！</p>';
            return;
        }

        container.innerHTML = sessions.map(session => `
            <div class="session-item">
                <div class="session-info">
                    <h3>${escapeHtml(session.session_num)} - 《${escapeHtml(session.book_title)}》</h3>
                    <p>🎤 主持人：${escapeHtml(session.host)}</p>
                    <p>📅 ${escapeHtml(session.start_date)} 至 ${escapeHtml(session.end_date)}</p>
                </div>
                <div class="session-actions">
                    <button class="btn-secondary" onclick="deleteSession(${session.id})">删除</button>
                </div>
            </div>
        `).join('');
    } catch (err) {}
}

async function loadSessionSelects() {
    try {
        const sessions = await apiRequest('/sessions', 'GET');

        const optionsHtml = '<option value="">请选择期数</option>' +
            sessions.map(s => `<option value="${s.id}">${escapeHtml(s.session_num)} - 《${escapeHtml(s.book_title)}》</option>`).join('');

        document.getElementById('sessionSelect').innerHTML = optionsHtml;
        document.getElementById('statsSessionSelect').innerHTML = optionsHtml;
    } catch (err) {}
}

async function deleteSession(id) {
    if (!confirm('确定要删除这期吗？相关的笔记和评论也会被删除。')) {
        return;
    }

    try {
        await apiRequest(`/sessions/${id}`, 'DELETE');
        showAlert('期数已删除', 'success');
        loadSessions();
        loadSessionSelects();
    } catch (err) {}
}

async function loadNotes() {
    const noteSubmitCard = document.getElementById('noteSubmitCard');
    const notesListCard = document.getElementById('notesListCard');

    if (!currentSessionId) {
        noteSubmitCard.style.display = 'none';
        notesListCard.style.display = 'none';
        return;
    }

    noteSubmitCard.style.display = 'block';
    notesListCard.style.display = 'block';

    try {
        const notes = await apiRequest(`/notes?session_id=${currentSessionId}`, 'GET');

        const userSubmitted = notes.some(n => n.nickname === currentUser);
        document.getElementById('noteSubmittedMsg').style.display = userSubmitted ? 'block' : 'none';
        document.getElementById('noteForm').style.display = userSubmitted ? 'none' : 'block';

        const container = document.getElementById('notesList');

        if (notes.length === 0) {
            container.innerHTML = '<p style="color: #999; text-align: center; padding: 20px;">暂无笔记，成为第一个提交的人吧！</p>';
            return;
        }

        container.innerHTML = notes.map(note => renderNoteCard(note)).join('');
    } catch (err) {}
}

function renderNoteCard(note) {
    const isOwnNote = note.nickname === currentUser;
    const liked = isLiked(note.id);

    return `
        <div class="note-item ${note.is_featured ? 'featured' : ''}">
            <div class="note-header">
                <div class="note-author">
                    👤 ${escapeHtml(note.nickname)}
                    ${note.is_featured ? '<span class="featured-badge">⭐ 精选</span>' : ''}
                </div>
                <span class="note-time">${escapeHtml(note.submitted_at)}</span>
            </div>
            <div class="note-content">${escapeHtml(note.content)}</div>
            <div class="note-actions">
                <button class="like-btn ${liked ? 'liked' : ''}" 
                        onclick="handleLike(${note.id}, '${escapeHtml(note.nickname)}')"
                        ${isOwnNote ? 'disabled style="opacity: 0.5; cursor: not-allowed;"' : ''}>
                    ❤️ ${note.like_count}
                </button>
                <button class="comment-btn" 
                        onclick="openCommentsModal(${note.id}, '${escapeHtml(note.nickname)}', '${escapeHtml(note.content)}')"
                        ${isOwnNote ? 'disabled style="opacity: 0.5; cursor: not-allowed;"' : ''}>
                    💬 评论
                </button>
                <button class="feature-btn ${note.is_featured ? 'active' : ''}" 
                        onclick="handleFeature(${note.id})">
                    ${note.is_featured ? '⭐ 取消精选' : '⭐ 标记精选'}
                </button>
            </div>
        </div>
    `;
}

async function handleLike(noteId, noteOwner) {
    if (!currentUser) {
        showAlert('请先设置昵称', 'error');
        return;
    }

    if (noteOwner === currentUser) {
        showAlert('不能给自己的笔记点赞', 'error');
        return;
    }

    if (isLiked(noteId)) {
        showAlert('你已经点过赞了', 'error');
        return;
    }

    try {
        await apiRequest('/likes', 'POST', {
            note_id: noteId,
            nickname: currentUser,
        });
        markAsLiked(noteId);
        loadNotes();
        showAlert('点赞成功', 'success');
    } catch (err) {}
}

async function handleFeature(noteId) {
    const token = getSessionToken(currentSessionId);
    if (!token) {
        showAlert('您没有管理权限，请先输入管理Token', 'error');
        const inputToken = prompt('请输入管理Token:');
        if (inputToken) {
            saveSessionToken(currentSessionId, inputToken);
            handleFeature(noteId);
        }
        return;
    }

    try {
        await apiRequest(`/notes/${noteId}/feature`, 'POST', {
            admin_token: token,
        });
        loadNotes();
        showAlert('操作成功', 'success');
    } catch (err) {}
}

function openCommentsModal(noteId, noteOwner, noteContent) {
    if (!currentUser) {
        showAlert('请先设置昵称', 'error');
        return;
    }

    if (noteOwner === currentUser) {
        showAlert('不能评论自己的笔记', 'error');
        return;
    }

    currentNoteId = noteId;
    document.querySelector('.note-info').innerHTML = `
        <h4>📝 ${escapeHtml(noteOwner)} 的笔记</h4>
        <p>${escapeHtml(noteContent)}</p>
    `;
    document.getElementById('commentsModal').style.display = 'flex';
    loadComments(noteId);
}

async function loadComments(noteId) {
    try {
        const comments = await apiRequest(`/comments?note_id=${noteId}`, 'GET');
        const container = document.getElementById('commentsList');

        if (comments.length === 0) {
            container.innerHTML = '<p style="color: #999; text-align: center; padding: 20px;">暂无评论</p>';
            return;
        }

        container.innerHTML = comments.map(comment => `
            <div class="comment-item">
                <div class="comment-header">
                    <span class="comment-author">${escapeHtml(comment.nickname)}</span>
                    <span class="comment-time">${escapeHtml(comment.created_at)}</span>
                </div>
                <div class="comment-content">${escapeHtml(comment.content)}</div>
            </div>
        `).join('');
    } catch (err) {}
}

async function loadStats(sessionId) {
    try {
        const stats = await apiRequest(`/stats/${sessionId}`, 'GET');

        document.getElementById('statsContent').innerHTML = `
            <div class="stats-card">
                <div class="stat-item">
                    <div class="stat-number">${stats.submitter_count}</div>
                    <div class="stat-label">📝 提交人数</div>
                </div>
                <div class="stat-item">
                    <div class="stat-number">${stats.comment_count}</div>
                    <div class="stat-label">💬 评论总数</div>
                </div>
            </div>
        `;
    } catch (err) {}
}

function escapeHtml(str) {
    const div = document.createElement('div');
    div.textContent = str;
    return div.innerHTML;
}
