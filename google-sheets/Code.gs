const DEFAULT_API_URL = 'https://your-public-gateway-url.example.com';

function onOpen() {
  SpreadsheetApp.getUi()
    .createMenu('CashCraft')
    .addItem('Настроить адрес API и войти (JWT)', 'setupAndLogin')
    .addSeparator()
    .addItem('Отправить бюджеты', 'syncBudgets')
    .addItem('Отправить транзакции', 'syncTransactions')
    .addItem('Загрузить отчет за период', 'loadSummaryReport')
    .addToUi();
}

function getConfig() {
  const props = PropertiesService.getUserProperties();
  return {
    apiUrl: props.getProperty('API_URL') || DEFAULT_API_URL,
    token: props.getProperty('JWT_TOKEN') || ''
  };
}

function setupAndLogin() {
  const ui = SpreadsheetApp.getUi();
  const cfg = getConfig();

  const urlResp = ui.prompt('Адрес Gateway API', 'Текущий: ' + cfg.apiUrl, ui.ButtonSet.OK_CANCEL);
  if (urlResp.getSelectedButton() !== ui.Button.OK) return;
  const apiUrl = (urlResp.getResponseText().trim() || cfg.apiUrl).replace(/\/+$/, '');

  const emailResp = ui.prompt('Вход в CashCraft', 'Введите email:', ui.ButtonSet.OK_CANCEL);
  if (emailResp.getSelectedButton() !== ui.Button.OK) return;
  const email = emailResp.getResponseText().trim();

  const passResp = ui.prompt('Пароль', 'Введите пароль (не короче 6 символов):', ui.ButtonSet.OK_CANCEL);
  if (passResp.getSelectedButton() !== ui.Button.OK) return;
  const password = passResp.getResponseText();

  const payload = JSON.stringify({ email: email, password: password });
  const options = {
    method: 'post',
    contentType: 'application/json',
    payload: payload,
    muteHttpExceptions: true
  };

  let resp = UrlFetchApp.fetch(apiUrl + '/api/auth/login', options);
  if (resp.getResponseCode() === 401) {
    resp = UrlFetchApp.fetch(apiUrl + '/api/auth/register', options);
  }

  const code = resp.getResponseCode();
  const body = JSON.parse(resp.getContentText());
  if (code !== 200 && code !== 201) {
    ui.alert('Ошибка авторизации (' + code + '): ' + (body.error || resp.getContentText()));
    return;
  }

  const props = PropertiesService.getUserProperties();
  props.setProperty('API_URL', apiUrl);
  props.setProperty('JWT_TOKEN', body.token);
  ui.alert('Вход выполнен, JWT-токен сохранен.');
}

function apiRequest(method, path, payloadObj) {
  const cfg = getConfig();
  if (!cfg.token) {
    throw new Error('Сначала выполните вход через меню CashCraft -> Настроить адрес API и войти (JWT)');
  }

  const options = {
    method: method,
    headers: {
      Authorization: 'Bearer ' + cfg.token
    },
    contentType: 'application/json',
    muteHttpExceptions: true
  };
  if (payloadObj !== undefined && payloadObj !== null) {
    options.payload = JSON.stringify(payloadObj);
  }

  const resp = UrlFetchApp.fetch(cfg.apiUrl + path, options);
  const code = resp.getResponseCode();
  const text = resp.getContentText();
  let data = null;
  try {
    data = JSON.parse(text);
  } catch (e) {
    data = { error: text };
  }
  return { code: code, data: data };
}

function syncBudgets() {
  const ui = SpreadsheetApp.getUi();
  const sheet = SpreadsheetApp.getActiveSpreadsheet().getSheetByName('Бюджеты');
  if (!sheet) {
    ui.alert('Лист "Бюджеты" не найден');
    return;
  }

  const rows = sheet.getDataRange().getValues();
  let saved = 0;
  for (let i = 1; i < rows.length; i++) {
    const category = String(rows[i][0] || '').trim();
    const limit = Number(rows[i][1]);
    if (!category || !limit) continue;

    const res = apiRequest('post', '/api/budgets', {
      category: category,
      limit: limit
    });

    if (res.code === 201) {
      sheet.getRange(i + 1, 3).setValue('OK');
      saved++;
    } else {
      sheet.getRange(i + 1, 3).setValue('Ошибка: ' + (res.data.error || res.code));
    }
  }
  ui.alert('Отправлено бюджетов: ' + saved);
}

function syncTransactions() {
  const ui = SpreadsheetApp.getUi();
  const sheet = SpreadsheetApp.getActiveSpreadsheet().getSheetByName('Транзакции');
  if (!sheet) {
    ui.alert('Лист "Транзакции" не найден');
    return;
  }

  const rows = sheet.getDataRange().getValues();
  let created = 0;
  let errors = 0;

  for (let i = 1; i < rows.length; i++) {
    const statusCell = sheet.getRange(i + 1, 5);
    if (String(statusCell.getValue()).indexOf('OK') === 0) continue;

    const amount = Number(rows[i][0]);
    const category = String(rows[i][1] || '').trim();
    const description = String(rows[i][2] || '').trim();
    const rawDate = rows[i][3];
    if (!category || !rawDate) continue;

    let dateStr = '';
    if (rawDate instanceof Date) {
      dateStr = Utilities.formatDate(rawDate, Session.getScriptTimeZone(), 'yyyy-MM-dd');
    } else {
      dateStr = String(rawDate).trim();
    }

    const res = apiRequest('post', '/api/transactions', {
      amount: amount,
      category: category,
      description: description,
      date: dateStr
    });

    if (res.code === 201) {
      statusCell.setValue('OK (id=' + res.data.id + ')');
      created++;
    } else {
      statusCell.setValue('Ошибка: ' + (res.data.error || res.code));
      errors++;
    }
  }

  ui.alert('Готово. Добавлено: ' + created + ', отклонено: ' + errors);
}

function loadSummaryReport() {
  const ui = SpreadsheetApp.getUi();
  const sheet = SpreadsheetApp.getActiveSpreadsheet().getSheetByName('Отчет');
  if (!sheet) {
    ui.alert('Лист "Отчет" не найден');
    return;
  }

  const fromVal = sheet.getRange('B1').getDisplayValue().trim();
  const toVal = sheet.getRange('B2').getDisplayValue().trim();
  if (!fromVal || !toVal) {
    ui.alert('Заполните даты периода в ячейках B1 (с) и B2 (по) в формате YYYY-MM-DD');
    return;
  }

  const res = apiRequest('get', '/api/reports/summary?from=' + encodeURIComponent(fromVal) + '&to=' + encodeURIComponent(toVal));
  if (res.code !== 200) {
    ui.alert('Ошибка получения отчета (' + res.code + '): ' + (res.data.error || 'неизвестная ошибка'));
    return;
  }

  const report = res.data;
  sheet.getRange('B3').setValue(report.total || 0);

  const lastRow = Math.max(sheet.getLastRow(), 6);
  if (lastRow >= 6) {
    sheet.getRange(6, 1, lastRow - 5, 4).clearContent();
  }

  const usageByCategory = {};
  (report.budget_usage || []).forEach(function (u) {
    usageByCategory[u.category] = u;
  });

  const categories = Object.keys(report.by_category || {}).sort();
  Object.keys(usageByCategory).forEach(function (cat) {
    if (categories.indexOf(cat) === -1) {
      categories.push(cat);
    }
  });
  categories.sort();

  const table = categories.map(function (cat) {
    const spent = (report.by_category && report.by_category[cat]) ? report.by_category[cat] : 0;
    const u = usageByCategory[cat];
    const limit = u ? u.limit : '';
    const percent = u ? u.percent + '%' : '-';
    return [cat, spent, limit, percent];
  });

  if (table.length > 0) {
    sheet.getRange(6, 1, table.length, 4).setValues(table);
  }
  ui.alert('Отчет загружен. Всего потрачено: ' + (report.total || 0));
}
