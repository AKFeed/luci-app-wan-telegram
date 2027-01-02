'use strict';
'require view';
'require rpc';

const rpcCall = (method, params) => rpc.declare({
    object:'wan-telegram', method:method, params:params || [], expect:{'':{}}, reject:true, nobatch:true
});
const updateRPC=rpcCall('update',['operation']);
const getStatus = rpcCall('status');
const pollStatus = rpcCall('poll',['revision']);
const refreshStatus = d=>d.revision?pollStatus(d.revision).catch(()=>getStatus()):getStatus();
const clearHistory = rpcCall('clear_history');
const trimHistory = rpcCall('trim_history');
const saveSettings = rpcCall('save',['enabled','backup','token','chat','label','channels','startup','delay','reserve_delay','direct','scan_hours','network','summary','night']);
const scanPool = rpcCall('rescan'), checkVPN = rpcCall('check'), sendTest = rpcCall('test');
const catalog='__EN__';
const setLanguage=rpcCall('language',['lang']);
const setAlerts=rpcCall('alert_language',['lang']);
let language='ru';
const tr=id=>catalog[id][language==='en'?1:0];
const presets=()=> [['0',tr('Сразу')], ['30',tr('30 сек')], ['60',tr('1 мин')], ['120',tr('2 мин')], ['300',tr('5 мин')], ['600',tr('10 мин')], ['900',tr('15 мин')]];
const draw = {
    pulse:'M2 12h5l4-8 4 16 3-8h4',
    up:'m6 15 6-6 6 6',
    port:'M3 5h18v12h-5v3H8v-3H3z M7 9v3m5-3v3m5-3v3',
    swap:'M3 7h17l-4-4m5 14H4l4 4',
    list:'M3 4h18v6H3zM3 14h18v6H3zM7 7h1m-1 10h1',
    book:'M5 3h14v18H5zM9 8h6M9 12h6m-6 4h3',
    globe:'M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0M3 12h18 M12 3c-5 5-5 13 0 18M12 3c5 5 5 13 0 18',
    download:'M12 3v12m-5-5 5 5 5-5M4 16v4h16v-4',
    box:'M12 2 3 7v10l9 5 9-5V7z M3 7l9 5 9-5M12 12v10M7.5 4.5l9 5',
    trash:'M3 6h18M9 6V3h6v3M5 6l1 15h12l1-15M10 10v7m4-7v7',
    send:'M21 3 3 10l7.5 3.5L14 21z M10.5 13.5 21 3',
    refresh:'M20 5v5h-5 M4 19v-5h5 M4.5 9a8 8 0 0 1 14.8-1l.7 2 M19.5 15a8 8 0 0 1-14.8 1L4 14',
    clock:'M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0ZM12 7v5l3 2',
    bell:'M5 10a7 7 0 0 1 14 0c0 3 1 5 2 6.5H3C4 15 5 13 5 10ZM10 20c1 1.6 3 1.6 4 0',
    settings:'M3 7h3m5 0h10M3 17h10m5 0h3 M11 7a2.5 2.5 0 1 1-5 0 2.5 2.5 0 1 1 5 0Zm7 10a2.5 2.5 0 1 1-5 0 2.5 2.5 0 1 1 5 0Z',
    bot:'M12 3v4M5 7h14q2 0 2 2v9q0 2-2 2H5q-2 0-2-2V9q0-2 2-2ZM8 12v2m8-2v2M1 12v3m22-3v3',
    check:'M5 12.5 10 17 20 6.5',
    shield:'M12 2 4 5v6c0 5 3 8 8 11 5-3 8-6 8-11V5z M8.5 12l2.5 2.5 4.5-5',
    down:'m6 9 6 6 6-6',
    info:'M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0ZM12 11v5m0-9v.4'
};
function icon(name) {
    const ns='http://www.w3.org/2000/svg', svg=document.createElementNS(ns,'svg'), path=document.createElementNS(ns,'path');
    svg.setAttribute('viewBox','0 0 24 24');
    svg.setAttribute('aria-hidden','true');
    svg.setAttribute('class','tg-icon tg-'+name);
    path.setAttribute('d',draw[name]);
    svg.appendChild(path);
    return svg;
}
function el(tag, cls, content) {
    const node=E(tag,{'class':cls});
    if (typeof content==='string') node.textContent=content;
    else if (content) node.append(...content);
    return node;
}
function box(cls,children) {return el('div',cls,children);}
function note(t) {return el('span','sub',t);}
function serverLabel(name) {
    // Tachyon tags contain two regional indicators, often without a space.
    const pair=/^([\u{1F1E6}-\u{1F1FF}]{2})\s*/u.exec(name);
    const label=el('strong','node-name',pair?name.slice(pair[0].length):name);
    if(pair) label.prepend(el('span','node-flag',pair[1]));
    label.title=name;
    return label;
}
function title(symbol,t) {return el('h3','title',[icon(symbol),t]);}
function action(t,cls,fn,symbol) {
    const node=el('button',cls,symbol?[icon(symbol),t]:t);
    node.type='button';
    node.addEventListener('click',fn);
    return node;
}
function setting(input,t,help) {
    input.setAttribute('role','switch');
    input.setAttribute('aria-label',t);
    return el('label','setting',[box('caption',[el('strong','',t),note(help)]),input,el('span','track')]);
}
/*__DASHBOARD__*/
function route(r) {return r==='backup'?tr('Отдельный VPN'):r==='tachyon'?'Tachyon':r==='direct'?tr('Напрямую'):tr('Нет маршрута');}
function explain(r) {
    if(r.error==='scan_hours')return tr('Выбери интервал проверки серверов.');
    const errors={network:tr('Проверь имена интерфейсов, портов и политики. Имена и подписи каналов должны быть уникальными.'),module:tr('Для резервной доставки установи модуль VPN.'),name:tr('Укажи имя роутера от 1 до 48 знаков с буквой или цифрой.'),busy:tr('Роутер занят. Повтори через несколько секунд.'),mode:tr('Сначала включи резервный VPN и сохрани настройки.'),io:tr('Не удалось записать настройки на роутер.'),invalid:tr('Проверь токен бота и числовой ID личного чата.'),channels:tr('Выбери режим интернета.'),delay:tr('Выбери задержку сообщения.')};
    if(errors[r.error]) return errors[r.error];
    if(r.code===401||r.code===404) return tr('Telegram отклонил токен. Проверь его в BotFather.');
    if(r.code===400||r.code===403) return tr('Нет доступа к чату. Проверь ID и отправь боту /start.');
    if(r.code===429) return tr('Telegram ограничил частоту запросов. Повтори позже.');
    if(r.route==='direct') return tr('Telegram недоступен напрямую. Проверь интернет или включи VPN.');
    if(r.route==='missing') return tr('Нет сохранённых серверов для отправки через отдельный VPN.');
    return tr('Telegram не ответил. Проверь интернет и доступность VPN.');
}
return view.extend({
    load: function() {return getStatus().catch(()=>({}));},
    render: function renderPage(data, selectedTab) {
        language=data.language==='en'?'en':'ru';
        const intervals=presets();
        if (!data.ok) return E('p',{},[tr('Не удалось получить настройки Telegram. '),E('button',{'class':'btn',type:'button',click:()=>location.reload()},tr('Повторить'))]);
        const root=box('tg-root'); root.id='tgwan';
        const night=E('input',{type:'checkbox',id:'tg-night'});
        const summarySwitch=E('input',{type:'checkbox',id:'tg-summary'});
        const enabled=E('input',{type:'checkbox'}), startup=E('input',{type:'checkbox'}), backup=E('input',{type:'checkbox'});
        const channels=E('select',{id:'tg-mode'},[
            E('option',{value:'auto'},tr('Авто')), E('option',{value:'single'},tr('Только WAN')), E('option',{value:'dual'},tr('С резервом'))]);
        const label=E('input',{type:'text',id:'tg-name',autocomplete:'off',maxlength:'48',placeholder:tr('AX3000T (Дача)')}),
            token=E('input',{type:'password',id:'tg-token',autocomplete:'new-password',spellcheck:'false',maxlength:'128'}),
            chat=E('input',{type:'text',id:'tg-chat',inputmode:'numeric',autocomplete:'off',maxlength:'16'});
        const name=el('span','router'), binding=el('span','binding'), code=el('code','pair');
        const stats=box('stats'), modeHint=note(''), status=box('feedback'), dirtyText=el('span','saved');
        status.setAttribute('role','status');
        status.setAttribute('aria-live','polite');
        function timer(id,caption) {
            const input=E('select',{id},intervals.map(([seconds,text])=>E('option',{value:seconds},text)));
            const hint=note('');
            const node=box('setting mode',[box('caption',[E('label',{'for':id},caption),hint]),input]);
            return {node,input,hint,
                get value(){return input.value;},
                set value(s){input.value=s;},
                get period(){return period(this.value);}
            };
        }
        const sw=timer('tg-delay',tr('Переход на резерв')), loss=timer('tg-loss',tr('Потеря резерва'));
        const timers=[sw.input,loss.input];
        const save=action(tr('Сохранить'),'primary',()=>run('save'),'check');
        const reset=action(tr('Отменить'),'ghost',()=>{fill(data);message('');});
        const test=action(tr('Отправить тест'),'secondary',()=>run('test'),'send');
        const check=action(tr('Проверить VPN'),'secondary',()=>run('check'),'shield');
        const refresh=action('','square',()=>run('refresh'),'refresh');
        refresh.title=tr('Обновить статус'); refresh.setAttribute('aria-label',refresh.title);
        check.title=tr('Проверить доступ к чату через отдельный VPN без сообщения');
        test.title=tr('Отправить одно тестовое сообщение в Telegram');
        const vpn=E('input',{type:'checkbox',id:'tg-vpn'});
        backup.id='tg-backup';
        const vpnOption=setting(vpn,tr('Использовать VPN'),'');
        const rescan=action(tr('Проверить серверы'),'secondary',()=>run('rescan'),'refresh');
        const scanHours=E('select',{id:'tg-scan-hours','aria-describedby':'tg-next-scan'},[
            E('option',{value:'1'},tr('Каждый час')),
            E('option',{value:'3'},tr('Каждые 3 часа')),
            E('option',{value:'6'},tr('Каждые 6 часов')),
            E('option',{value:'12'},tr('Каждые 12 часов')),
            E('option',{value:'24'},tr('Раз в сутки')),
            E('option',{value:'0'},tr('При обновлении подписки'))
        ]);
        const nextScan=note('');
        nextScan.id='tg-next-scan';
        const schedule=box('wp-schedule',[
            box('caption',[E('label',{for:scanHours.id},[icon('clock'),tr('Автопроверка')]),nextScan]),scanHours
        ]);
        const poolHint=note(''), poolStatus=note(''), grid=box('node-grid'), scanBox=box('panel scan-box',[
            box('server-top',[box('server-title',[el('strong','',tr('Серверы для Telegram')),poolHint]),rescan]),
            schedule,poolStatus,grid
        ]);
        grid.setAttribute('role','table');
        grid.setAttribute('aria-label',tr('Серверы для Telegram'));
        let order=0, renderedNodes='';
        function drawPool(items) {
            serverRows(grid,items,order,()=>{
                order=order===1?-1:1;
                drawPool(items);
                grid.querySelector('.wp-sort')?.focus({preventScroll:true});
            });
        }
        poolStatus.setAttribute('role','status');
        const switchBackup=setting(backup,tr('VPN без Tachyon'),tr('Если Tachyon недоступен, бот подключится к одному из проверенных серверов подписки.'));
        const noModule=box('server-top module',[box('server-title',[el('strong','',tr('VPN без Tachyon')),note(tr('Для резервной отправки нужен дополнительный модуль.'))]),action(tr('К модулям'),'secondary',()=>openFold(updatesFold),'box')]);
        const fallback=box('fallback',[switchBackup,noModule]);
        const dateText=t=>new Date(t*1000).toLocaleString(language==='en'?'en-GB':'ru-RU',{day:'2-digit',month:'2-digit',hour:'2-digit',minute:'2-digit',timeZone:'Europe/Moscow'})+tr(' МСК');
        let scanTimer=0;
        function showSchedule(){
            const p=data.pool||{};
            nextScan.textContent=scanHours.value!==(data.scan_hours??'3')?tr('Новый интервал начнёт действовать после сохранения.'):
                scanHours.value==='0'?tr('Проверка по расписанию выключена.'):
                !p.running&&p.next?tr('Следующая по расписанию · ')+dateText(p.next):
                tr('Интервал отсчитывается от последней успешной проверки.');
        }
        function updatePool(pool) {
            clearTimeout(scanTimer);
            const p=pool||{}, info=p.scan||{}, items=p.nodes||[];
            poolHint.textContent=p.checked?tr('Обновлено ')+dateText(p.checked)+tr(' · выбрано ')+items.length+tr(' из ')+p.candidates:
                items.length?tr('Сохранённый список · замеров пока нет'):tr('Подбор запустится после настройки бота и VPN.');
            const failed={missing:tr('В конфигурации Tachyon нет совместимых серверов.'),unreachable:tr('Telegram не ответил через проверенные серверы.'),limit:tr('Telegram ограничил запросы.'),chat:tr('Не удалось подтвердить доступ к чату.'),io:tr('Не удалось сохранить результат.'),interrupted:tr('Предыдущая проверка прервалась.'),changed:tr('Настройки изменились во время проверки.')};
            const warning=failed[info.state];
            poolStatus.textContent=p.running?(info.done===3?tr('Подтверждаю доступ к чату…'):tr('Проверка Telegram · завершено замеров ')+(info.done||0)+tr(' из 3 на каждом сервере…')):
                info.state==='deferred'?tr('Проверка отложена. Роутер повторит её после завершения других задач и стабилизации связи.'):
                warning?warning+(items.length?tr(' Сохранён прежний список.'):''):
                p.checked?tr('Наведи курсор на полоску, чтобы увидеть задержку, или на оценку стабильности, чтобы открыть график. На телефоне коснись нужного элемента.'):'';
            poolStatus.className='sub scan-info'+(warning&&!p.running?' alert-text':'');
            const signature=JSON.stringify(items);
            if(signature!==renderedNodes){
                drawPool(items);
                renderedNodes=signature;
            }
            count.textContent=String(items.length);
            count.hidden=!items.length;
            rescan.classList.toggle('loading',!!p.running);
            rescan.lastChild.textContent=p.running?tr('Идёт проверка…'):tr('Проверить серверы');
            if(p.running) scanTimer=setTimeout(pollScan,4000);
        }
        async function pollScan(){
            if(!root.isConnected || !data.pool?.running)return;
            if(!document.hidden&&!dirty&&!busy&&!data.updates?.busy){
                const previous=data;
                try {
                    const d=await refreshStatus(previous);
                    if(d.ok&&!d.unchanged&&root.isConnected&&data===previous&&!dirty&&!busy){
                        data=d;
                        scanHours.value=d.scan_hours??'3';
                        updatePool(d.pool);
                        renderStatus(d);
                        controls();
                        return;
                    }
                }catch(e){poolStatus.textContent=tr('Обнови статус, чтобы увидеть результат.');}
            }
            if(root.isConnected&&data.pool?.running){
                clearTimeout(scanTimer);
                scanTimer=setTimeout(pollScan,4000);
            }
        }
        const botTitle=title('bot',tr('Бот и получатель'));
        const account=box('account-body',[
            box('fields',[
                el('label','field',[tr('Имя роутера'),label]),
                el('label','field',[tr('Токен бота'),token]),
                el('label','field',[tr('ID личного чата'),chat])]),
            note(tr('Для нового бота отправь ему /start в Telegram. Оставь токен и ID пустыми, чтобы сохранить текущую привязку.')),
            box('pairline',[el('strong','',tr('Код привязки')),code,note(tr('Одинаковый для одного бота и чата на всех роутерах.'))])
        ]);
        if (location.protocol==='http:') {
            const link=E('a',{href:'https://'+location.hostname+location.pathname},tr('открой LuCI по HTTPS'));
            account.prepend(box('warning',[tr('Перед вводом токена '),link,'.']));
        }
        account.prepend(botTitle);
        const footer=box('bottom',[dirtyText,box('tg-buttons',[reset,save])]);
        const auto=E('input',{type:'checkbox',id:'tg-auto'});
        const build=el('strong','build'), releaseText=note(''), releaseHint=note(''), moduleText=note('');
        const inspect=action(tr('Проверить обновления'),'inspect',()=>manage('check'),'refresh');
        const upgrade=action(tr('Обновить'),'install',()=>manage('upgrade'),'download');
        const addon=action(tr('Установить модуль'),'addon',()=>manage(data.vpn_installed?'remove':'install'),'download');
        const mod=box('server-top module',[box('server-title',[el('strong','',tr('Модуль VPN')),moduleText]),addon]);
        const project=E('a',{href:'https://github.com/AKFeed/luci-app-wan-telegram/releases',target:'_blank',rel:'noopener noreferrer'},tr('Открыть выпуски на GitHub ↗'));
        const releasePanel=box('release',[
            box('server-top',[box('server-title',[build,releaseText,releaseHint]),box('tg-buttons',[inspect,upgrade])]),
            setting(auto,tr('Устанавливать автоматически'),tr('Раз в сутки роутер проверяет стабильный выпуск на GitHub. По умолчанию он только показывает доступную версию.')),
            box('trust',[icon('shield'),note(tr('Перед установкой проверяются подпись Ed25519 и контрольные суммы пакетов. Обновляются только установленные компоненты.')),project])
        ]);
        const results={
            no_backup:tr('Не удалось подготовить подписанные пакеты для отката. Обновление отменено.'),
            unhealthy:tr('Текущая установка не прошла проверку. Пакеты не изменены.'),
            rolled_back:tr('Обновление не прошло проверку. Предыдущая версия восстановлена.'),
            restore_failed:tr('Автоматический откат не завершён. Проверь установленные пакеты вручную.'),
            quarantined:tr('Автоустановка этого выпуска приостановлена после сбоя. Повторить можно вручную.'),
            current:tr('Установлена последняя версия.'),available:tr('Есть новая версия.'),installed:tr('Модуль установлен. Включи резервную доставку и сохрани настройки.'),removed:tr('Модуль удалён.'),updated:tr('Пакеты обновлены. Перезагрузи страницу.'),
            network:tr('GitHub недоступен. Проверь подключение и время на роутере.'),signature:tr('Подпись или параметры выпуска не прошли проверку.'),hash:tr('Контрольная сумма пакета не совпала.'),space:tr('Недостаточно свободного места для установки.'),opkg:tr('Ошибка установки. Проверь пакеты в разделе «Система → Программное обеспечение».'),inuse:tr('Сначала отключи резервный VPN и сохрани настройки.'),busy:tr('Роутер занят. Повтори попытку позже.'),io:tr('Не удалось записать данные на роутер.')};
        const positive=['current','available','installed','removed','updated'];
        const tabAlert=el('span','bubble');
        const alerts=action('','wp-alert-lang',toggleAlerts);
        alerts.id='tg-alert-language';
        function showAlerts(code){
            alerts.value=code;
            alerts.replaceChildren(icon('swap'),code==='ru'?'Русский':'English');
            alerts.title=code==='ru'?tr('Переключить уведомления на английский'):tr('Переключить уведомления на русский');
            alerts.setAttribute('aria-label',alerts.title);
        }
        async function toggleAlerts(){
            const previous=data.alert_language||'ru', chosen=previous==='ru'?'en':'ru';
            if(busy||data.updates?.busy)return;
            busy='alerts';controls();
            try{
                const r=await setAlerts(chosen);
                if(!r.ok||r.language!==chosen)throw Error();
                data.alert_language=chosen;
                showAlerts(chosen);
                message(chosen==='en'?tr('Новые сообщения в Telegram будут на английском.'):tr('Новые сообщения в Telegram будут на русском.'),'good');
            }catch(e){
                showAlerts(previous);
                message(tr('Не удалось записать настройки на роутер.'),'bad');
            }finally{busy='';controls();}
        }
        const hero=box('wp-hero'),count=el('span','wp-count');
        const delays=note(''),deliveryHint=note(''),versionHint=note('');
        const alertFold=fold('alerts','bell',tr('Уведомления'),delays,[
            box('wp-settings-grid',[
                box('events',[title('bell',tr('Что отправлять')),
                    setting(enabled,tr('Сбои интернета'),tr('Смена канала и отчёт после восстановления связи.')),
                    setting(summarySwitch,tr('Сводка коротких сбоев'),tr('Одно сообщение, если за 30 минут было хотя бы 3 сбоя короче заданной задержки.')),
                    setting(startup,tr('Запуск роутера'),tr('Штатная перезагрузка, внезапное отключение или сбой ядра.')),
                    box('setting mode',[box('caption',[E('label',{'for':'tg-alert-language'},tr('Язык уведомлений в Telegram')),note(tr('Сохраняется сразу. Язык интерфейса останется прежним.'))]),alerts])]),
                box('delay',[title('clock',tr('Каналы и задержки')),
                    box('setting mode',[box('caption',[E('label',{'for':'tg-mode'},tr('Каналы интернета')),modeHint]),channels]),sw.node,loss.node,
                    setting(night,tr('Ночной режим · 23:00–08:00 МСК'),tr('Ночью сообщать только о полной потере интернета, внезапной перезагрузке или сбое ядра. Остальные уведомления собрать в одну сводку к 08:00.'))])])
        ],!!data.configured);
        const net=networkEditor(()=>{message('');controls();});
        const toServers=action(tr('Открыть список серверов'),'wp-link',()=>show(1),'list');
        const botFold=fold('delivery','send',tr('Бот и доставка'),deliveryHint,[box('wp-settings-grid',[
            account,box('delivery',[title('shield',tr('Маршрут до Telegram')),vpnOption,fallback,toServers])])],!data.configured);
        const updatesFold=fold('updates','refresh',tr('Обновления и модули'),versionHint,[
            box('wp-settings-grid',[releasePanel,box('modules',[title('box',tr('Дополнительные компоненты')),mod])])
        ],false);
        function openFold(fold){
            show(2);
            fold.open=true;
            fold.querySelector('summary').focus({preventScroll:true});
            fold.scrollIntoView({block:'nearest'});
        }
        const history=timeline(()=>openFold(alertFold),dateText,keep=>run('clear',keep));
        const empty=box('panel wp-empty',[title('shield',tr('Серверы для Telegram')),note(tr('Для списка серверов включи «VPN без Tachyon».')),
            action(tr('Настроить доставку'),'wp-link',()=>openFold(botFold))]);
        const pages=[box('pane',[history.panel]),box('pane',[scanBox,empty]),box('pane',[alertFold,net.panel,botFold,updatesFold])];
        let current=selectedTab??(data.configured?0:2);
        const nav=box('wp-tabs');
        nav.setAttribute('aria-label',tr('Разделы WAN Pulse'));
        const tabs=[tr('Обзор'),tr('Серверы'),tr('Настройки')].map((t,i)=>{
            const button=action(t,'wp-tab',()=>show(i),['book','list','settings'][i]);
            button.id='tg-tab-'+i;
            button.setAttribute('aria-controls','tg-page-'+i);
            pages[i].id='tg-page-'+i;
            if(i===1) button.append(count);
            if(i===2) button.append(tabAlert);
            nav.append(button);
            return button;
        });
        function show(index){
            current=index;
            tabs.forEach((b,i)=>{b.setAttribute('aria-pressed',String(i===index));pages[i].hidden=i!==index;});
            footer.hidden=index!==2&&!dirty;
        }
        let watch=0;
        function maintenance(d){
            const u=d.updates||{}, info=u.info||{}, installed=!!d.vpn_installed;
            auto.checked=!!u.auto;
            build.textContent='WAN Pulse  ·  '+(u.version||'—');
            releaseText.textContent=u.busy?tr('Проверка и обработка пакетов…'):u.available?tr('Доступна версия ')+info.latest:info.checked?tr('Последняя проверка ')+dateText(info.checked):tr('Первой проверки ещё не было.');
            releaseHint.textContent=u.busy?'':results[info.result]||'';
            releaseHint.className='sub '+(positive.includes(info.result)?'success':'alert-text');
            upgrade.hidden=!u.available;
            versionHint.textContent=(u.version||'—')+' · '+(u.available?tr('Есть обновление'):u.auto?tr('Автоустановка'):tr('Только проверка'));
            tabAlert.hidden=!u.available;
            tabAlert.textContent='1';
            moduleText.textContent=installed?(d.backup&&d.configured?tr('Установлен и включён. Для удаления отключи «VPN без Tachyon» в разделе «Бот и доставка».'):tr('Установлен · 5,56 МиБ. Резервная доставка выключена.')):tr('Дополнительные 5,56 МиБ. Нужен для отправки через VLESS при сбое Tachyon.');
            addon.lastChild.textContent=installed?tr('Удалить модуль'):tr('Установить модуль');
            addon.classList.toggle('remove',installed);
            addon.firstChild.firstChild.setAttribute('d',installed?draw.trash:draw.download);
            noModule.hidden=installed;
            switchBackup.hidden=!installed;
            clearTimeout(watch);
            if(u.busy) watch=setTimeout(async()=>{
                if(!root.isConnected)return;
                try{
                    const next=await refreshStatus(data);
                    if(next.unchanged){maintenance(data);return;}
                    if(!next.ok)throw Error();
                    if(!dirty&&!busy) fill(next);
                    else {data.updates=next.updates;maintenance(data);controls();}
                    if(!next.updates.busy && !dirty) message(results[next.updates.info.result]||'',positive.includes(next.updates.info.result)?'good':'bad');
                }catch(e){message(tr('Обнови страницу для проверки результата установки.'),'bad');data.updates.busy=false;controls();}
            },1600);
        }
        async function manage(op){
            if(busy||dirty||data.updates?.busy){auto.checked=!!data.updates?.auto;return;}
            const prompts={enable:tr('Автоматически устанавливать подписанные стабильные выпуски при работающем основном WAN?'),install:tr('Скачать и установить модуль VPN из текущего выпуска на GitHub?'),remove:tr('Удалить модуль VPN? Настройки и сохранённые серверы останутся на роутере.'),upgrade:tr('Обновить установленные компоненты WAN Pulse? После установки обнови страницу.')};
            if(prompts[op]&&!window.confirm(prompts[op])){auto.checked=!!data.updates?.auto;return;}
            busy=op;controls();message('');
            try{
                const r=await updateRPC(op);
                if(!r.ok){message(results[r.error]||explain(r),'bad');return;}
                if(r.updates){
                    data.updates=r.updates;
                    maintenance(data);
                    message(r.updates.auto?tr('Автоустановка включена.'):tr('Включена только проверка обновлений.'),'good');
                }else{
                    data.updates.busy=true;maintenance(data);
                    message(tr('Операция запущена. Дождись результата.'));
                }
            }catch(e){message(tr('Не удалось получить ответ роутера. Обнови страницу.'),'bad');}
            finally{auto.checked=!!data.updates?.auto;busy='';controls();}
        }
        auto.addEventListener('change',()=>manage(auto.checked?'enable':'disable'));
        const logo=E('img',{src:'__LOGO__',width:52,height:52,alt:'','class':'logo'});
        const targetLanguage=language==='ru'?'en':'ru';
        const languagePicker=action(targetLanguage.toUpperCase(),'wp-lang',()=>switchLanguage(targetLanguage),'globe');
        languagePicker.id='tg-language';
        languagePicker.title=tr('Переключить интерфейс на английский');
        languagePicker.setAttribute('aria-label',languagePicker.title);
        async function switchLanguage(lang){
            if(dirty){message(tr('Сохрани или отмени изменения перед сменой языка.'),'bad');return;}
            if(busy||data.updates?.busy)return;
            busy='language';controls();
            try{
                const r=await setLanguage(lang);
                if(!r.ok||r.language!==lang) throw Error();
                clearTimeout(watch);clearTimeout(scanTimer);
                const replacement=renderPage({...data,language:lang},current);
                root.replaceWith(replacement);
                replacement.querySelector('#tg-language')?.focus({preventScroll:true});
            }catch(e){busy='';controls();message(tr('Не удалось записать настройки на роутер.'),'bad');}
        }
        const firstChoice=box('panel language-start',[
            box('server-title',[el('strong','','Выбери язык · Choose a language'),note('Интерфейс WAN Pulse / WAN Pulse interface')]),
            box('tg-buttons',[action('Русский','lang-opt',()=>switchLanguage('ru')),action('English','lang-opt',()=>switchLanguage('en'))])
        ]);
        firstChoice.hidden=!!data.language;
        root.lang=language;
        root.append(
            E('style',{},'__CSS__'),
            box('wp-top',[
                box('head',[logo,box('brand',[box('namebar',[el('h2','','WAN Pulse'),binding]),box('desc',[name,languagePicker])]),box('tg-buttons tools',[refresh,check,test])]),
                hero,stats
            ]),
            firstChoice,nav,status,...pages,footer
        );
        let busy='',dirty=false;
        show(current);
        function message(t,cls) {
            status.className='feedback '+(cls||'');
            status.textContent=t;
        }
        function changed() {
            return net.changed() || scanHours.value!==(data.scan_hours??'3') || sw.value!==(data.delay||'300') || loss.value!==(data.reserve_delay||'300') || channels.value!==data.channels || enabled.checked!==data.enabled ||
                night.checked!==!!data.night || summarySwitch.checked!==!!data.summary || startup.checked!==!!data.startup || !vpn.checked!==!!data.direct || (vpn.checked && backup.checked!==data.backup) || label.value.trim()!==(data.label||'') ||
                !!(token.value.trim()||chat.value.trim());
        }
        function controls() {
            dirty=changed();
            const lock=!!busy||!!data.updates?.busy, off=!enabled.checked||channels.value==='single';
            for(const input of [enabled,summarySwitch,night,startup,vpn,backup,channels,label,token,chat]) input.disabled=lock;
            net.controls(lock,channels.value,enabled.checked);
            firstChoice.querySelectorAll('button').forEach(button=>button.disabled=lock||dirty);
            firstChoice.hidden=!!data.language||dirty;
            languagePicker.disabled=lock;
            alerts.disabled=lock;
            backup.disabled=lock||!data.vpn_installed;
            for(const input of [addon,auto,inspect,upgrade]) input.disabled=lock||dirty;
            if(data.vpn_installed&&data.backup&&data.configured)addon.disabled=true;
            footer.hidden=current!==2&&!dirty;
            inspect.classList.toggle('loading',!!data.updates?.busy);
            for(const input of timers) input.disabled=lock||off;
            delays.textContent=off?tr('Задержки отключены'):tr('Задержки · ')+sw.period+' / '+loss.period;
            deliveryHint.textContent=!data.configured?tr('Нет привязки'):!vpn.checked?tr('Напрямую'):backup.checked?tr('Tachyon + резервный VPN'):'Tachyon';
            const reason=!enabled.checked?tr('Включи «Сбои интернета», чтобы получать уведомления.'):
                channels.value==='single'?tr('В режиме «Только WAN» резерв не отслеживается.'):'';
            sw.hint.textContent=reason||(sw.value==='0'?tr('Бот сразу сообщит о переключении и возврате.'):
                tr('Короткие сбои будут пропущены. Интернет переключится сразу.'));
            loss.hint.textContent=off?tr('Настройка действует при включённых уведомлениях и наличии резерва.'):
                loss.value==='0'?tr('Бот сразу сообщит о потере и восстановлении резерва.'):
                tr('Если резерв вернётся раньше, бот пропустит оба сообщения.');
            modeHint.textContent=channels.value==='single'?tr('Отслеживается только основной канал.'):channels.value==='dual'?tr('Отслеживаются все указанные каналы.'):tr('Резерв учитывается после первого успешного подключения.');
            const useVPN=vpn.checked, reserve=useVPN&&backup.checked;
            scanHours.disabled=lock||!reserve;
            showSchedule();
            fallback.hidden=!useVPN;
            scanBox.hidden=!reserve;
            empty.hidden=reserve;
            toServers.hidden=!reserve;
            rescan.disabled=lock||dirty||!data.configured||!!data.pool?.running;
            vpnOption.querySelector('.sub').textContent=useVPN?tr('Основная доставка через Tachyon.'):tr('Бот подключается к Telegram напрямую. Tachyon и серверы VPN не требуются.');
            check.lastChild.textContent=reserve?tr('Проверить VPN'):useVPN?tr('Проверить Tachyon'):tr('Проверить связь');
            check.title=(reserve?tr('Проверить отдельный VPN'):useVPN?tr('Проверить Tachyon'):tr('Проверить прямой доступ к Telegram'))+tr(' без отправки сообщения');
            save.disabled=lock||!dirty; reset.disabled=lock; reset.hidden=!dirty;
            test.disabled=check.disabled=lock||dirty||!data.configured;
            refresh.disabled=lock||dirty;
            history.clear.disabled=lock||dirty||!data.live?.events?.length;
            footer.classList.toggle('pending',dirty);
            dirtyText.textContent=busy==='save'?tr('Сохранение…'):dirty?tr('Изменения не сохранены'):tr('Настройки сохранены');
            root.setAttribute('aria-busy',String(lock));
            [save,check,test,refresh].forEach((b,i)=>b.classList.toggle('loading',busy===['save','check','test','refresh'][i]));
        }
        function fill(d) {
            data=d;
            night.checked=!!d.night; summarySwitch.checked=!!d.summary; enabled.checked=d.enabled; startup.checked=!!d.startup; vpn.checked=!d.direct; backup.checked=!!d.vpn_installed&&(d.direct||!!d.backup);
            showAlerts(d.alert_language||'ru');
            maintenance(d);
            updatePool(d.pool);
            scanHours.value=d.scan_hours??'3';
            net.fill(d.network);
            label.value=d.label||''; channels.value=d.channels||'auto';
            sw.value=d.delay||'300'; loss.value=d.reserve_delay||'300';
            token.value=chat.value='';
            token.placeholder=d.configured?tr('Токен сохранён'):tr('Токен от BotFather');
            chat.placeholder=d.tail?'•••• '+d.tail:tr('Числовой ID');
            code.textContent=d.pair||tr('Нет привязки');
            binding.textContent=d.configured?tr('Бот настроен'):tr('Бот не настроен');
            binding.classList.toggle('unset',!d.configured);
            name.textContent=d.label||tr('Этот роутер');
            if(!d.configured)botFold.open=true;
            renderStatus(d);
            controls();
        }
        const moscowDay=()=>Math.floor((Date.now()+10800000)/86400000);
        let lastOverview='',lastHistory='',lastDay;
        function renderStatus(d){
            const live=d.live||{};
            const cards=JSON.stringify([d.network,live.states,live.ports,live.selected,live.wan,live.primary,live.standby,d.policy,d.reserve,d.monitored,d.configured,
                d.queued,d.enabled,d.summary,d.startup,d.backup,d.vpn_installed,d.direct]);
            if(cards!==lastOverview){
                overview(d,hero,stats);
                lastOverview=cards;
            }
            // Event timestamps change their date prefix at midnight in Moscow.
            const day=lastDay=moscowDay();
            const events=JSON.stringify([live.events,d.last,d.queued,d.enabled,d.channels,d.delay,d.reserve_delay,day]);
            if(events!==lastHistory){
                history.update(d);
                lastHistory=events;
            }
        }
        async function pollOverview(){
            if(!root.isConnected)return;
            const visible=!data.pool?.running&&(current===0||(current===1&&!scanBox.hidden));
            if(!document.hidden&&visible&&!busy&&!dirty&&!data.updates?.busy&&!root.querySelector('.wp-dashboard :focus')){
                const previous=data;
                try{
                    const d=await refreshStatus(previous);
                    if(root.isConnected&&d.ok&&data===previous&&!dirty&&!busy&&current!==2){
                        if(!d.unchanged)fill(d);
                        else if(lastDay!==moscowDay())renderStatus(data);
                    }
                }catch(_){ /* keep the last confirmed sample */ }
            }
            if(root.isConnected)setTimeout(pollOverview,30000);
        }
        setTimeout(pollOverview,30000);
        async function run(op,keepRecent) {
            if(busy||op!=='save'&&dirty) return;
            if(op==='clear'&&(typeof keepRecent!=='boolean'||!data.live?.events?.length))return;
            if(op==='save') {
                if(!label.value.trim()) {openFold(botFold);label.focus();message(tr('Укажи имя роутера.'),'bad');return;}
                if(data.queued&&((data.enabled&&!enabled.checked)||(data.startup&&!startup.checked)||token.value.trim()||chat.value.trim())&&
                    !window.confirm(tr('Отключение удалит ожидающие сообщения выбранного типа. Смена бота или чата очистит всю очередь. Продолжить?'))) return;
            }
            busy=op;controls();message('');
            let accepted=false;
            try {
                const r=await (op==='refresh'?getStatus():op==='clear'?(keepRecent?trimHistory():clearHistory()):op==='rescan'?scanPool():op==='check'?checkVPN():op==='test'?sendTest():
                    saveSettings(enabled.checked,vpn.checked&&backup.checked,token.value.trim(),chat.value.trim(),label.value.trim(),channels.value,startup.checked,sw.value,loss.value,!vpn.checked,scanHours.value,net.value(),summarySwitch.checked,night.checked));
                if(!r.ok) {
                    if(op==='save'&&['name','invalid','chat'].includes(r.error)){openFold(botFold);}
                    message(op==='clear'?tr('Не удалось очистить историю событий. Попробуй ещё раз.'):explain(r),'bad');return;
                }
                accepted=true;
                if(op==='save') {token.value=chat.value='';}
                if(op==='rescan') await new Promise(resolve=>setTimeout(resolve,300));
                const d=op==='refresh'?r:op==='check'?data:r.status||await getStatus();
                if(!d.ok) throw Error();
                fill(d);
                message(op==='clear'?(keepRecent?tr('В журнале оставлены последние 6 событий.'):tr('История событий очищена.')):op==='save'?tr('Настройки сохранены.'):op==='rescan'?tr('Проверка запущена. Результаты появятся на вкладке «Серверы».'):
                    op==='check'?(r.route==='direct'?tr('Telegram доступен напрямую.'):r.route==='backup'?tr('Telegram доступен через отдельный VPN.'):tr('Telegram доступен через Tachyon.')):
                    op==='test'?(r.route==='direct'?tr('Тест отправлен напрямую.'):tr('Тест отправлен через ')+route(r.route)+'.'):tr('Статус обновлён.'),'good');
            } catch(e) {
                message(accepted?tr('Действие выполнено. Обнови страницу, чтобы увидеть актуальный статус.'):tr('Роутер не ответил. Обнови страницу для проверки.'),'bad');
            } finally {busy='';controls();}
        }
        for(const input of [enabled,vpn,backup,startup,summarySwitch,night,channels,scanHours,...timers]) input.addEventListener('change',()=>{
            message('');controls();
        });
        for(const input of [label,token,chat]) input.addEventListener('input',()=>{
            message('');
            if(changed()!==dirty) controls();
        });
        fill(data);
        return root;
    },
    handleSaveApply:null, handleSave:null, handleReset:null
});
