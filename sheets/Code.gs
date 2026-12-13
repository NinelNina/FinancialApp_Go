function onOpen() {
  SpreadsheetApp.getUi().createMenu('Мои расходы')
    .addItem('Подготовить листы', 'setup')
    .addItem('Войти или зарегистрироваться', 'showLogin')
    .addItem('Отправить выбранную строку', 'submitRow')
    .addItem('Обновить отчёт', 'report')
    .addItem('Выйти', 'logout').addToUi();
}

function setup() {
  const book = SpreadsheetApp.getActive();
  const tabs = {
    'Траты': ['Дата', 'Категория', 'Сумма', 'Описание', 'Статус'],
    'Бюджеты': ['Категория', 'Лимит', 'Статус'],
    'Отчёт': ['Начало периода', 'Конец периода', 'Всего расходов']
  };
  Object.entries(tabs).forEach(([name, cols]) => {
    const existing = book.getSheetByName(name);
    if (existing && existing.getLastRow() > 0) return;
    const s = existing || book.insertSheet(name);
    s.setFrozenRows(1);
    s.setColumnWidths(1, cols.length, 175);
    s.setRowHeight(1, 36);
    s.getRange(1,1,1,cols.length).setValues([cols]).setBackground('#163654').setFontColor('white').setFontWeight('bold');
    s.getRange(2,1,1,cols.length).setBackground('#e4f6f1');
    if (name === 'Траты') s.getRange('A2:A').setNumberFormat('yyyy-mm-dd');
    if (name === 'Отчёт') {
      const now = new Date();
      s.getRange('A2:B2').setValues([[new Date(now.getFullYear(), now.getMonth(), 1), now]]).setNumberFormat('yyyy-mm-dd');
      s.getRange('A4:C4').setValues([['Категория','Расходы','Доля бюджета']]).setBackground('#13786a').setFontColor('white');
    }
  });
  book.toast('Выберите «Мои расходы» → «Войти или зарегистрироваться»');
}

function showLogin() {
  const html = HtmlService.createHtmlOutput(`<style>body{font:15px Arial;color:#163654}input,button{box-sizing:border-box;padding:10px;width:100%;margin:5px 0}button{background:#13786a;color:white;border:0}</style>
    <form onsubmit="return false">
    Адрес вашего туннеля<input id="url" placeholder="https://имя.ngrok-free.dev">
    Почта приложения<input id="email" type="email">
    Пароль приложения<input id="pw" type="password" autocomplete="off">
    <button onclick="send(false)">Войти</button><button onclick="send(true)">Зарегистрироваться</button>
    <div id="msg"></div></form>
    <script>
    function send(register) {
      const get = id => document.getElementById(id).value;
      document.getElementById('msg').textContent='Подключение…';
      google.script.run.withSuccessHandler(()=>google.script.host.close())
        .withFailureHandler(e=>document.getElementById('msg').textContent=e.message)
        .connect(get('url'),get('email'),get('pw'),register);
    }
    </script>`).setWidth(410).setHeight(385);
  SpreadsheetApp.getUi().showModalDialog(html, 'Доступ к приложению');
}

function connect(url,email,password,register) {
  url = url.trim().replace(/\/$/,'');
  if (!/^https:\/\/[a-z0-9-]+\.ngrok-free\.(dev|app)$/.test(url)) throw Error('Укажите HTTPS-адрес вашего домена ngrok');
  const data = request_(url,register ? '/auth/register' : '/auth/login',{email,password});
  PropertiesService.getUserProperties().setProperties({gateway:url,token:data.token});
  SpreadsheetApp.getActive().toast('Вход выполнен');
}

function logout() {
  const props = PropertiesService.getUserProperties();
  props.deleteProperty('token');
  props.deleteProperty('gateway');
}

function request_(url,path,body,token) {
  const options = {method:body?'post':'get',muteHttpExceptions:true,followRedirects:false};
  options.headers = {'ngrok-skip-browser-warning':'1'};
  if (token) options.headers.Authorization='Bearer '+token;
  if (body) {
    options.contentType='application/json';
    options.payload=JSON.stringify(body);
  }
  const res=UrlFetchApp.fetch(url+path,options);
  let result;
  try { result=JSON.parse(res.getContentText()); }
  catch(e) { throw Error('Проверьте адрес туннеля и запуск Gateway'); }
  if (res.getResponseCode()===401) throw Error('Войдите заново или проверьте пароль');
  if (res.getResponseCode()>=300) throw Error(result.error||'Ошибка запроса');
  return result;
}

function api_(path,body) {
  const p=PropertiesService.getUserProperties().getProperties();
  if (!p.token) throw Error('Сначала войдите в приложение');
  return request_(p.gateway,path,body,p.token);
}

function date_(v) {
  if (!(v instanceof Date)) throw Error('Укажите дату в ячейке');
  return Utilities.formatDate(v,SpreadsheetApp.getActive().getSpreadsheetTimeZone(),'yyyy-MM-dd');
}

function submitRow() {
  const lock=LockService.getDocumentLock();
  lock.waitLock(5000);
  try {
    const s=SpreadsheetApp.getActiveSheet(), row=s.getActiveCell().getRow();
    const isTx=s.getName()==='Траты';
    if (row<2||(!isTx&&s.getName()!=='Бюджеты')) throw Error('Выберите строку с данными на листе Траты или Бюджеты');
    const [a,b,c,d,state]=s.getRange(row,1,1,5).getValues()[0];
    if (isTx && state) throw Error('Строка уже отправлена. Для новой траты выберите другую строку.');
    if (isTx) {
      const tx=api_('/api/transactions',{date:date_(a),category:String(b).trim(),amount:Number(c),description:String(d)});
      s.getRange(row,5).setValue('Сохранено №'+tx.id);
    } else {
      api_('/api/budgets',{category:String(a).trim(),limit:Number(b)});
      s.getRange(row,3).setValue('Сохранено');
    }
    SpreadsheetApp.flush();
  } finally { lock.releaseLock(); }
}

function report() {
  const s=SpreadsheetApp.getActive().getSheetByName('Отчёт');
  if (!s || s.getRange('A4').getValue()!=='Категория') throw Error('Сначала подготовьте листы');
  const [a,b]=s.getRange('A2:B2').getValues()[0];
  const r=api_('/api/reports/summary?from='+date_(a)+'&to='+date_(b));
  const names=[...new Set([...Object.keys(r.by_category),...Object.keys(r.budget_percent)])].sort();
  const rows=names.map(name=>["'"+name, Object.prototype.hasOwnProperty.call(r.by_category,name)?r.by_category[name]:0,
    Object.prototype.hasOwnProperty.call(r.budget_percent,name)?r.budget_percent[name]/100:'—']);
  if (s.getLastRow()>4) s.getRange(5,1,s.getLastRow()-4,3).clearContent();
  s.getRange('C2').setValue(r.total).setNumberFormat('#,##0.00');
  if (rows.length) {
    s.getRange(5,1,rows.length,3).setValues(rows);
    s.getRange(5,2,rows.length).setNumberFormat('#,##0.00');
    s.getRange(5,3,rows.length).setNumberFormat('0.00%');
  }
  s.activate();
}
