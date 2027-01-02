// Dashboard components. All device and subscription strings are text nodes.
function line(cls,children){return box('wp-line '+cls,children);}
function badge(text,tone='good'){return el('span','wp-badge '+tone,text);}
function speedText(n){
    if(!(n>0))return tr('Нет данных');
    return n>=1000?(n/1000).toLocaleString(language==='en'?'en-GB':'ru-RU')+tr(' Гбит/с'):n+tr(' Мбит/с');
}
function portCard(caption,symbol,port,isActive,state,description,expected){
    const down=state==='offline',slow=(expected||port?.previous)>port?.speed && port?.speed>0;
    const value=down?tr('Нет интернета'):speedText(port?.speed);
    const status=down?tr('Сбой'):isActive?tr('Активен'):state==='online'?tr('Готов'):tr('Нет данных');
    const info=down&&port?.speed?tr('Порт · ')+speedText(port.speed):slow?(expected?tr('Норма · '):tr('Было '))+speedText(expected||port.previous):description;
    return box('wp-stat'+(isActive?' active':'')+(slow||symbol==='swap'&&isActive?' amber':''),[
        line('wp-spread',[line('wp-label',[icon(symbol),caption]),badge(status,down?'red':slow||symbol==='swap'&&isActive?'amber':isActive||state==='online'?'good':'muted')]),
        el('strong','wp-value',value),note(info)
    ]);
}
function overview(d,hero,stats){
    const live=d.live||{},wan=d.policy==='wan',reserve=d.policy==='wan2',offline=d.policy==='offline';
    const ports=d.network?.ports||[{label:'WAN'},{label:'LAN2'}], primary=ports[0], backup=ports[live.selected>0?live.selected:1];
    const main=primary.label, extra=backup?.label||'LAN2', multiple=ports.length>2;
    const slow=wan&&live.primary?.speed>0&&(primary.expected||live.primary.previous)>live.primary.speed;
    const label=slow?tr('Скорость порта снизилась'):wan?tr('Интернет доступен'):reserve?tr('Работает резерв'):offline?tr('Интернет недоступен'):tr('Состояние неизвестно');
    const headline=slow?main+' · '+speedText(live.primary.speed):wan?tr('Основной WAN').replace('WAN',()=>main):reserve?tr('Резервный LAN2').replace('LAN2',()=>extra):offline?tr('Связь потеряна'):tr('Нет данных');
    const standby=multiple?tr('Резервов в сети · ')+(live.states||[]).slice(1).filter(t=>t==='online').length+' / '+(ports.length-1):(d.reserve==='online'?tr('LAN2 готов к переключению'):d.reserve==='offline'?tr('LAN2 недоступен'):tr('Статус LAN2 неизвестен')).replace('LAN2',()=>extra);
    const detail=slow?(primary.expected?tr('Норма · '):tr('Было '))+speedText(primary.expected||live.primary.previous):wan?(d.monitored?standby:tr('Только WAN').replace('WAN',()=>main)):reserve?tr('Основной канал недоступен'):offline?tr('Ожидание восстановления связи'):tr('Проверь отслеживание в mwan3.');
    hero.dataset.mood=offline?'red':reserve||slow||wan&&d.reserve==='offline'?'amber':'normal';
    hero.replaceChildren(box('wp-copy',[badge(label),el('strong','wp-headline',headline),el('span','wp-explain',detail)]));
    const cards=[portCard(main,'port',live.primary,wan,live.wan,tr('Основной канал'),primary.expected)];
    if(d.monitored) ports.slice(1).forEach((port,i)=>{
        const active=reserve&&(live.selected??1)===i+1;
        cards.push(portCard(port.label,'swap',live.ports?.[i+1]||live.standby,active,
            live.states?.[i+1]??d.reserve,tr('Резервный канал'),port.expected));
    });
    stats.classList.toggle('wp-many',cards.length>2);
    const queued=d.queued?tr('В очереди — ')+d.queued:'';
    cards.push(box('wp-stat wp-telegram',[
        line('wp-spread',[line('wp-label',[icon('send'),'Telegram']),badge(!d.configured?tr('Нет привязки'):offline?tr('Нет связи'):tr('Настроен'),!d.configured||offline?'red':'good')]),
        el('strong','wp-value',!d.configured?tr('Нет привязки'):offline?tr('Ждёт связи'):d.direct?tr('Напрямую'):'Tachyon'),
        note(queued||(!d.enabled&&!d.startup?tr('Выключены'):!d.direct&&d.backup&&d.vpn_installed?tr('Резервный VPN включён'):tr('Без резервного VPN')))]));
    stats.classList.toggle('wp-single',!d.monitored);
    stats.replaceChildren(...cards);
}
function latencyChart(samples){
    const svg=document.createElementNS('http://www.w3.org/2000/svg','svg');
    svg.setAttribute('viewBox','0 0 220 58');
    svg.setAttribute('aria-hidden','true');
    const add=(name,attrs)=>{
        const node=document.createElementNS(svg.namespaceURI,name);
        for(const [key,value] of Object.entries(attrs))node.setAttribute(key,value);
        svg.append(node);
    };
    const peak=Math.max(...samples,1);
    const step=206/(samples.length-1);
    add('path',{d:'M7 7H213M7 29H213M7 51H213',class:'wp-guides'});
    let path='',join=false;
    const points=[];
    samples.forEach((ms,i)=>{
        const x=7+i*step, y=51-44*ms/peak;
        if(i&&i%3===0)add('path',{d:'M'+(x-step/2)+' 4v50',class:'wp-cycle'});
        if(ms){
            path+=(join?'L':'M')+x+' '+y;
            points.push({cx:x,cy:y,r:3});
        }else add('path',{d:'M'+(x-3)+' 47l6 6m0-6 -6 6',class:'wp-miss'});
        join=!!ms;
    });
    add('path',{d:path,class:'wp-curve'});
    for(const point of points)add('circle',point);
    return svg;
}
function stabilityCell(v,i){
    const samples=v.samples||[], good=samples.filter(ms=>ms>0);
    const grade={high:tr('Высокая'),medium:tr('Средняя'),low:tr('Низкая')}[v.stability];
    if(!grade||!good.length||samples.length<3)return el('span','sub',tr('Нет данных'));
    const min=tr('Мин. ')+Math.min(...good)+tr(' мс'),max=tr('Макс. ')+Math.max(...good)+tr(' мс');
    const tip=el('span','wp-samples',[
        el('span','wp-scale',[tr('История замеров'),el('strong','',good.length+'/'+samples.length)]),
        latencyChart(samples),el('span','wp-scale',[el('span','',min),el('span','',max)])
    ]);
    if(good.length<samples.length)tip.append(el('span','wp-missed',tr('× Нет ответа')));
    tip.id='tg-samples-'+i;
    tip.setAttribute('role','tooltip');
    tip.hidden=true;
    const button=action(grade,'wp-stability',()=>{button.focus({preventScroll:true});show();},'pulse');
    const cell=el('span','wp-stable-cell wp-'+v.stability,[button,tip]);
    button.setAttribute('aria-label',tr('Стабильность')+' · '+grade);
    button.setAttribute('aria-describedby',tip.id);
    function show(){
        tip.hidden=false;
        const rect=button.getBoundingClientRect();
        tip.classList.toggle('below',rect.top<tip.offsetHeight+60 && innerHeight-rect.bottom>rect.top);
    }
    button.addEventListener('pointerenter',e=>{if(e.pointerType==='mouse')show();});
    button.addEventListener('pointerleave',e=>{if(e.pointerType==='mouse')tip.hidden=true;});
    button.addEventListener('focus',show);
    button.addEventListener('blur',()=>{tip.hidden=true;});
    button.addEventListener('keydown',e=>{if(e.key==='Escape')tip.hidden=true;});
    return cell;
}
function serverRows(grid,items,sortOrder,onSort){
    grid.replaceChildren();
    if(!items.length)return;
    const sort=action(tr('Задержка'),'wp-sort',onSort,sortOrder<0?'down':'up');
    const sortable=el('span','wp-meter-title',[sort]);
    const head=line('wp-tr wp-thead',[el('span','',tr('Сервер')),sortable,el('span','',tr('Проверки')),el('span','',tr('Стабильность'))]);
    head.setAttribute('role','row');
    for(const c of head.children)c.setAttribute('role','columnheader');
    sortable.setAttribute('aria-sort',sortOrder>0?'ascending':sortOrder<0?'descending':'none');
    grid.append(head);
    const rows=items.map((v,i)=>({v,i}));
    if(sortOrder)rows.sort((a,b)=>Number(!!b.v.hits)-Number(!!a.v.hits)||sortOrder*(a.v.ms-b.v.ms)||a.i-b.i);
    const max=Math.max(1,...items.map(v=>Number(v.ms)||0));
    for(const {v,i} of rows){
        const tag=serverLabel(String(v.name||(tr('Сервер ')+(i+1))));
        const track=el('span','wp-track',[el('span','wp-fill')]);
        track.firstChild.style.width=(v.hits?Math.max(1,Math.min(100,100*v.ms/max)):0)+'%';
        const delay=v.hits?v.ms+tr(' мс'):tr('Нет данных');
        const meter=el('span','wp-meter',[track,el('span','wp-ms',delay)]);
        meter.tabIndex=0;
        meter.setAttribute('aria-label',tr('Задержка')+' · '+delay);
        meter.addEventListener('pointerdown',e=>{if(e.pointerType==='touch')meter.focus({preventScroll:true});});
        meter.addEventListener('keydown',e=>{if(e.key==='Escape')meter.blur();});
        const cells=[line('wp-node',[el('span','node-rank',String(i+1).padStart(2,'0')),tag]),meter,
            el('span','node-hits'+(v.hits<3?' partial':''),v.hits?v.hits+'/3':'—'),stabilityCell(v,i)];
        cells.forEach(n=>n.setAttribute('role','cell'));
        const row=line('wp-tr tg-node',cells);
        row.setAttribute('role','row');
        grid.append(row);
    }
}
function fold(id,symbol,text,summary,content,opened){
    const panel=E('details',{id:'tg-'+id,'class':'wp-fold panel'},[
        E('summary',{},[box('wp-symbol',[icon(symbol)]),el('strong','wp-heading',text),summary,icon('down')]),
        box('wp-fold-body',content)]);
    panel.open=opened;
    return panel;
}
function eventInfo(e){
    const delayed=e.delay?tr('Задержка · ')+period(e.delay):'';
    const via=route(e.route);
    switch(e.kind){
    case 'wan':return ['check','good',tr('Основной канал снова в сети'),e.label||'WAN'];
    case 'wan2':return ['swap','amber',tr('Переход на резерв'),[e.label,delayed].filter(Boolean).join(' · ')||'WAN → LAN2'];
    case 'backup-switch':return ['swap','amber',tr('Смена резервного канала'),e.label];
    case 'start-wan':return ['port','good',tr('Основной WAN').replace('WAN',()=>e.label||'WAN'),tr('Начало наблюдения')];
    case 'start-wan2':return ['swap','amber',tr('Резервный LAN2').replace('LAN2',()=>e.label||'LAN2'),tr('Начало наблюдения')];
    case 'offline':return ['info','red',tr('Интернет недоступен'),tr('Ожидание восстановления связи')];
    case 'reserve-up':return ['check','good',tr('Резервный канал снова в сети'),e.label||'LAN2'];
    case 'reserve-down':return ['info','amber',tr('LAN2 недоступен').replace('LAN2',()=>e.label||'LAN2'),delayed||tr('Основной канал')];
    case 'port':return ['port','good',tr('Скорость WAN').replace('WAN',()=>e.label||'WAN'),speedText(e.to)];
    case 'speed':return ['port',e.from>e.to?'amber':'good',tr('Изменилась скорость WAN').replace('WAN',()=>e.label||'WAN'),speedText(e.from)+' → '+speedText(e.to)];
    case 'summary':return ['clock','amber',tr('Краткие сбои связи'),tr('За 30 минут · ')+e.from];
    case 'scan-failed':return ['shield','amber',tr('Не удалось обновить серверы'),tr('Серверы для Telegram')];
    case 'test':return ['send','blue',tr('Тест отправлен'),via];
    case 'sent':return ['send','blue',tr('Уведомление отправлено'),via];
    default:return ['info','red',e.kind==='test-failure'?tr('Тест не подтверждён'):tr('Отправка не подтверждена'),via+(e.code?' · '+e.code:'')];
    }
}
function period(seconds){return presets().find(x=>x[0]===String(seconds))?.[1]||'—';}
function historyDialog(onClear){
    const keep=E('input',{type:'checkbox',id:'tg-keep-recent'});
    const heading=title('clock',tr('Очистка истории'));
    heading.id='tg-clear-heading';
    const hint=note(tr('Сообщения в Telegram и очередь отправки сохранятся.'));
    hint.id='tg-clear-hint';
    const effect=note('');
    effect.setAttribute('aria-live','polite');
    const cancel=action(tr('Отмена'),'wp-cancel',()=>dialog.close());
    const confirm=action('','wp-confirm',()=>{
        const keepRecent=keep.checked;
        dialog.close();
        onClear(keepRecent);
    });
    const dialog=E('dialog',{'class':'wp-clear-dialog','aria-labelledby':heading.id,'aria-describedby':hint.id},[
        heading,hint,
        el('label','wp-keep',[keep,box('caption',[el('strong','',tr('Оставить последние 6 событий')),effect])]),
        line('wp-actions',[cancel,confirm])
    ]);
    let total=0;
    function update(){
        const remove=keep.checked?Math.max(0,total-6):total;
        effect.textContent=remove?tr('Записей к удалению — ')+remove+tr(' из ')+total:
            tr('Удалять нечего. Чтобы очистить весь журнал, сними галочку.');
        confirm.disabled=!remove;
        confirm.textContent=keep.checked?tr('Очистить'):tr('Удалить всё');
        confirm.classList.toggle('wp-clear-all',!keep.checked);
    }
    keep.addEventListener('change',update);
    function open(count){
        if(!count||dialog.open)return;
        total=count;
        keep.checked=true;
        update();
        dialog.showModal();
    }
    return {dialog,open};
}
function timeline(openDelays,stamp,onClear){
    const events=box('wp-list'),preview=box('panel wp-preview'),summary=box('panel wp-summary');
    const choice=historyDialog(onClear);
    const clear=action(tr('Очистить'),'wp-link wp-clear',()=>choice.open(current.live?.events?.length),'trash');
    clear.setAttribute('aria-haspopup','dialog');
    const heading=box('caption',[title('clock',tr('История событий')),note(tr('За сутки или последние 6'))]);
    const panel=box('wp-dashboard',[
        box('panel wp-history',[line('wp-spread',[heading,clear]),events,choice.dialog]),
        box('wp-stack',[preview,summary])]);
    let expanded=false,selected='',current;
    function update(d){
        current=d;
        const list=d.live?.events||[];
        clear.disabled=!list.length;
        if(!list.length){expanded=false;selected='';}
        const id=e=>[e.up,e.kind,e.text].join('-');
        const latest=list.find(e=>e.text);
        const focus=list.find(e=>e.text&&id(e)===selected)||latest;
        if(!focus||!expanded&&!list.slice(0,4).includes(focus))selected='';
        const shown=selected?focus:latest;
        const content=[title('send',selected&&shown!==latest?tr('Сообщение в Telegram'):tr('Последнее в Telegram'))];
        if(shown){
            const [sender,...body]=shown.text.trim().split('\n');
            const bubble=box('wp-message',[el('strong','wp-sender',sender),el('strong','wp-subject',body.shift()||''),el('span','wp-body',body.join('\n').trim())]);
            content.push(bubble,note(route(shown.route)+' · '+stamp(shown.time)));
        }else if(d.last?.time){
            const ok=d.last.code===200;
            const state=ok?(d.last.test?tr('Тест отправлен'):tr('Уведомление отправлено')):tr('Отправка не подтверждена');
            content.push(line('wp-receipt',[icon(ok?'check':'info'),state]));
            content.push(note(route(d.last.route)+' · '+stamp(d.last.time)));
            if(ok)content.push(note(tr('Текст сообщения не сохранился. Здесь появится следующее уведомление.')));
        }else content.push(note(tr('Здесь появится последнее отправленное сообщение.')));
        if(d.queued)content.push(note(tr('В очереди — ')+d.queued));
        preview.replaceChildren(...content);
        const rows=[];
        for(const e of list.slice(0,expanded?list.length:4)){
            const [symbol,tone,text,desc]=eventInfo(e);
            const item=e.text?el('button','wp-event wp-click'):box('wp-event');
            const time=el('time','wp-time',new Date(e.time*1000).toLocaleTimeString(language==='en'?'en-GB':'ru-RU',{hour:'2-digit',minute:'2-digit',timeZone:'Europe/Moscow'}));
            time.title=stamp(e.time);
            if(new Date(e.time*1000+10800000).toISOString().slice(0,10)!==new Date(Date.now()+10800000).toISOString().slice(0,10))time.textContent=stamp(e.time).split(',')[0]+' '+time.textContent;
            item.append(box('wp-symbol '+tone,[icon(symbol)]),box('wp-detail',[el('strong','',text),note([desc,e.detail].filter(Boolean).join(' · ')+(e.text?' ↗':''))]),time);
            if(e.text){
                item.type='button';
                item.setAttribute('aria-pressed',String(e===shown));
                item.addEventListener('click',()=>{
                    selected=id(e);
                    update(current);
                    events.querySelector('[aria-pressed=true]')?.focus({preventScroll:true});
                    if(panel.clientWidth<700)preview.scrollIntoView({block:'nearest'});
                });
            }
            rows.push(item);
        }
        if(!rows.length)rows.push(note(tr('Событий пока нет. Журнал хранится в памяти до перезагрузки.')));
        if(list.length>4)rows.push(action(expanded?tr('Свернуть историю'):tr('Показать все события')+' ('+list.length+')','wp-more',()=>{
            expanded=!expanded;
            if(!expanded)selected='';
            update(current);
            events.querySelector('.wp-more')?.focus({preventScroll:true});
        },expanded?'up':'down'));
        events.replaceChildren(...rows);
        const delayLine=(t,s)=>line('wp-spread',[line('wp-delay-label',[icon('clock'),t]),el('strong','',d.enabled&&d.channels!=='single'?period(s):'—')]);
        summary.replaceChildren(
            line('wp-spread',[el('strong','',tr('Задержка уведомлений')),action(tr('Изменить'),'wp-link',openDelays)]),
            delayLine(tr('Переход на резерв'),d.delay),
            delayLine(tr('Потеря резерва'),d.reserve_delay));
    }
    return {panel,update,clear};
}

function networkEditor(onChange){
    const text=(value,n=15,placeholder='')=>{
        const node=E('input',{type:'text',maxlength:n,autocomplete:'off',spellcheck:'false',placeholder});
        node.value=value;
        return node;
    };
    const field=(caption,node)=>el('label','field',[caption,node]);
    const policy=text('wan_failover'), rows=box('wp-channels'), summary=note('');
    const list=[];
    let saved='';
    function append(p){
        const name=text(p.name), label=text(p.label,24), device=text(p.device||'',15,tr('Авто'));
        const expected=E('select',{},[0,10,100,1000,2500,5000,10000,25000,40000,100000].map(n=>
            E('option',{value:String(n)},n?speedText(n):tr('Выкл.'))));
        expected.value=String(p.expected||0);
        const row={name,label,device,expected};
        const remove=action(tr('Убрать'),'wp-link',()=>{
            list.splice(list.indexOf(row),1);
            row.node.remove();
            onChange();
        },'trash');
        row.node=box('wp-channel',[
            line('wp-spread',[el('strong','',list.length?tr('Резервный канал'):tr('Основной канал')),...(list.length?[remove]:[])]),
            field(tr('Интерфейс'),name),field(tr('Подпись'),label),field(tr('Порт'),device),field(tr('Норма скорости'),expected)
        ]);
        list.push(row);
        rows.append(row.node);
    }
    const add=action(tr('Добавить резерв'),'secondary',()=>{
        if(list.length>=6)return;
        let i=2;
        while(list.some(r=>r.name.value==='wan'+i||r.label.value==='LAN'+i))i++;
        append({name:'wan'+i,label:'LAN'+i});
        onChange();
        list[list.length-1].name.focus();
    },'port');
    const panel=fold('network','port',tr('Интерфейсы и скорость'),summary,[
        box('wp-net',[box('wp-net-head',[field(tr('Политика mwan3'),policy),
            note(tr('Укажи имена из mwan3. Первый канал основной. Если порт не указан, роутер возьмёт его из настроек сети.'))]),
            rows,line('wp-net-foot',[add,note(tr('Если скорость порта ниже нормы минуту, бот сообщит об этом. Возврат к норме тоже подтверждается минуту.'))])])
    ],false);
    panel.addEventListener('input',onChange);
    panel.addEventListener('change',onChange);
    function value(){
        return JSON.stringify({policy:policy.value.trim(),ports:list.map(p=>({
            name:p.name.value.trim(),label:p.label.value.trim(),device:p.device.value.trim(),expected:Number(p.expected.value)
        }))});
    }
    return {panel,value,changed:()=>saved!==value(),
        fill(n){
            rows.replaceChildren();
            list.length=0;
            policy.value=n?.policy||'wan_failover';
            (n?.ports||[{name:'wan',label:'WAN'},{name:'wan2',label:'LAN2'}]).forEach(append);
            saved=value();
        },
        controls(lock,mode,enabled){
            const single=mode==='single';
            policy.disabled=lock||single;
            add.hidden=single;
            add.disabled=lock||list.length>=6;
            list.forEach((p,i)=>{
                p.node.hidden=single&&i>0;
                p.node.querySelectorAll('input,button,select').forEach(el=>el.disabled=lock);
                p.expected.disabled=lock||!enabled;
            });
            summary.textContent=list.slice(0,single?1:6).map(p=>p.label.value.trim()).join(' · ');
        }
    };
}
