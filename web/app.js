// PK95 Patch web UI: single page app (vanilla JS), design of PK95 Core.
// Icons, helpers, API, toasts, dialogs and forms are copied from PK95 Monitoring (up to the
// "PK95 Patch" banner) – keep them in sync.
"use strict";

const ICONS = {
"home": "M2.25 12l8.954-8.955c.44-.439 1.152-.439 1.591 0L21.75 12M4.5 9.75v10.125c0 .621.504 1.125 1.125 1.125H9.75v-4.875c0-.621.504-1.125 1.125-1.125h2.250c.621 0 1.125.504 1.125 1.125V21h4.125c.621 0 1.125-.504 1.125-1.125V9.75M8.25 21h8.25",
"apps": "M3.75 6A2.25 2.25 0 016 3.75h2.25A2.25 2.25 0 0110.5 6v2.25a2.25 2.25 0 01-2.25 2.25H6a2.25 2.25 0 01-2.25-2.25V6zM3.75 15.75A2.25 2.25 0 016 13.5h2.25a2.25 2.25 0 012.25 2.25V18a2.25 2.25 0 01-2.25 2.25H6A2.25 2.25 0 013.75 18v-2.25zM13.5 6a2.25 2.25 0 012.25-2.25H18A2.25 2.25 0 0120.25 6v2.25A2.25 2.25 0 0118 10.5h-2.25a2.25 2.25 0 01-2.25-2.25V6zM13.5 15.75a2.25 2.25 0 012.25-2.25H18a2.25 2.25 0 012.25 2.25V18A2.25 2.25 0 0118 20.25h-2.25A2.25 2.25 0 0113.5 18v-2.25z",
"server": "M21.75 17.25v-.228a4.5 4.5 0 00-.12-1.03l-2.268-9.64a3.375 3.375 0 00-3.285-2.602H7.923a3.375 3.375 0 00-3.285 2.602l-2.268 9.64a4.5 4.5 0 00-.12 1.03v.228m19.5 0a3 3 0 01-3 3H5.25a3 3 0 01-3-3m19.5 0a3 3 0 00-3-3H5.25a3 3 0 00-3 3m16.5 0h.008v.008h-.008v-.008zm-3 0h.008v.008h-.008v-.008z",
"rocket": "M15.59 14.37a6 6 0 01-5.84 7.38v-4.8m5.84-2.58a14.98 14.98 0 006.16-12.12A14.98 14.98 0 009.631 8.41m5.96 5.96a14.926 14.926 0 01-5.841 2.58m-.119-8.54a6 6 0 00-7.381 5.84h4.8m2.581-5.84a14.927 14.927 0 00-2.58 5.84m2.699 2.7c-.103.021-.207.041-.311.06a15.09 15.09 0 01-2.448-2.448 14.9 14.9 0 01.06-.312m-2.24 2.39a4.493 4.493 0 00-1.757 4.306 4.493 4.493 0 004.306-1.758M16.5 9a1.5 1.5 0 11-3 0 1.5 1.5 0 013 0z",
"cog": "M9.594 3.94c.09-.542.56-.94 1.11-.94h2.593c.55 0 1.02.398 1.11.94l.213 1.281c.063.374.313.686.645.87.074.04.147.083.22.127.324.196.72.257 1.075.124l1.217-.456a1.125 1.125 0 011.37.49l1.296 2.247a1.125 1.125 0 01-.26 1.431l-1.003.827c-.293.24-.438.613-.431.992a6.759 6.759 0 010 .255c-.007.378.138.75.43.99l1.005.828c.424.35.534.954.26 1.43l-1.298 2.247a1.125 1.125 0 01-1.369.491l-1.217-.456c-.355-.133-.75-.072-1.076.124a6.57 6.57 0 01-.22.128c-.331.183-.581.495-.644.869l-.213 1.28c-.09.543-.56.941-1.11.941h-2.594c-.55 0-1.02-.398-1.11-.94l-.213-1.281c-.062-.374-.312-.686-.644-.87a6.52 6.52 0 01-.22-.127c-.325-.196-.72-.257-1.076-.124l-1.217.456a1.125 1.125 0 01-1.369-.49l-1.297-2.247a1.125 1.125 0 01.26-1.431l1.004-.827c.292-.24.437-.613.43-.992a6.932 6.932 0 010-.255c.007-.378-.138-.75-.43-.99l-1.004-.828a1.125 1.125 0 01-.26-1.43l1.297-2.247a1.125 1.125 0 011.37-.491l1.216.456c.356.133.751.072 1.076-.124.072-.044.146-.087.22-.128.332-.183.582-.495.644-.869l.214-1.281z M15 12a3 3 0 11-6 0 3 3 0 016 0z",
"plus": "M12 4.5v15m7.5-7.5h-15",
"pencil": "M16.862 4.487l1.687-1.688a1.875 1.875 0 112.652 2.652L10.582 16.07a4.5 4.5 0 01-1.897 1.13L6 18l.8-2.685a4.5 4.5 0 011.13-1.897l8.932-8.931zm0 0L19.5 7.125M18 14v4.75A2.25 2.25 0 0115.75 21H5.25A2.25 2.25 0 013 18.75V8.25A2.25 2.25 0 015.25 6H10",
"trash": "M14.74 9l-.346 9m-4.788 0L9.26 9m9.968-3.21c.342.052.682.107 1.022.166m-1.022-.165L18.16 19.673a2.25 2.25 0 01-2.244 2.077H8.084a2.25 2.25 0 01-2.244-2.077L4.772 5.79m14.456 0a48.108 48.108 0 00-3.478-.397m-12 .562c.34-.059.68-.114 1.022-.165m0 0a48.11 48.11 0 013.478-.397m7.5 0v-.916c0-1.18-.91-2.164-2.09-2.201a51.964 51.964 0 00-3.32 0c-1.18.037-2.09 1.022-2.09 2.201v.916m7.5 0a48.667 48.667 0 00-7.5 0",
"play": "M5.25 5.653c0-.856.917-1.398 1.667-.986l11.54 6.348a1.125 1.125 0 010 1.971l-11.54 6.347a1.125 1.125 0 01-1.667-.985V5.653z",
"stop": "M5.25 7.5A2.25 2.25 0 017.5 5.25h9a2.25 2.25 0 012.25 2.25v9a2.25 2.25 0 01-2.25 2.25h-9a2.25 2.25 0 01-2.25-2.25v-9z",
"power": "M5.636 5.636a9 9 0 1012.728 0M12 3v9",
"refresh": "M16.023 9.348h4.992v-.001M2.985 19.644v-4.992m0 0h4.992m-4.993 0l3.181 3.183a8.25 8.25 0 0013.803-3.7M4.031 9.865a8.25 8.25 0 0113.803-3.7l3.181 3.182m0-4.991v4.99",
"external": "M13.5 6H5.25A2.25 2.25 0 003 8.25v10.5A2.25 2.25 0 005.25 21h10.5A2.25 2.25 0 0018 18.75V10.5m-10.5 6L21 3m0 0h-5.25M21 3v5.25",
"check": "M4.5 12.75l6 6 9-13.5",
"x": "M6 18L18 6M6 6l12 12",
"clock": "M12 6v6h4.5m4.5 0a9 9 0 11-18 0 9 9 0 0118 0z",
"warn": "M12 9v3.75m-9.303 3.376c-.866 1.5.217 3.374 1.948 3.374h14.71c1.73 0 2.813-1.874 1.948-3.374L13.949 3.378c-.866-1.5-3.032-1.5-3.898 0L2.697 16.126zM12 15.75h.007v.008H12v-.008z",
"key": "M15.75 5.25a3 3 0 013 3m3 0a6 6 0 01-7.029 5.912c-.563-.097-1.159.026-1.563.43L10.5 17.25H8.25v2.25H6v2.25H2.25v-2.818c0-.597.237-1.17.659-1.591l6.499-6.499c.404-.404.527-1 .43-1.563A6 6 0 1121.75 8.25z",
"globe": "M12 21a9.004 9.004 0 008.716-6.747M12 21a9.004 9.004 0 01-8.716-6.747M12 21c2.485 0 4.5-4.03 4.5-9S14.485 3 12 3m0 18c-2.485 0-4.5-4.03-4.5-9S9.515 3 12 3m0 0a8.997 8.997 0 017.843 4.582M12 3a8.997 8.997 0 00-7.843 4.582m15.686 0A11.953 11.953 0 0112 10.5c-2.998 0-5.74-1.1-7.843-2.918m15.686 0A8.959 8.959 0 0121 12c0 .778-.099 1.533-.284 2.253m0 0A17.919 17.919 0 0112 16.5c-3.162 0-6.133-.815-8.716-2.247m0 0A9.015 9.015 0 013 12c0-1.605.42-3.113 1.157-4.418",
"copy": "M15.75 17.25v3.375c0 .621-.504 1.125-1.125 1.125h-9.75a1.125 1.125 0 01-1.125-1.125V7.875c0-.621.504-1.125 1.125-1.125H6.75a9.06 9.06 0 011.5.124m7.5 10.376h3.375c.621 0 1.125-.504 1.125-1.125V11.25c0-4.46-3.243-8.161-7.5-8.876a9.06 9.06 0 00-1.5-.124H9.375c-.621 0-1.125.504-1.125 1.125v3.5m7.5 10.375H9.375a1.125 1.125 0 01-1.125-1.125v-9.25m12 6.625v-1.875a3.375 3.375 0 00-3.375-3.375h-1.5a1.125 1.125 0 01-1.125-1.125v-1.5a3.375 3.375 0 00-3.375-3.375H9.75",
"eye": "M2.036 12.322a1.012 1.012 0 010-.639C3.423 7.51 7.36 4.5 12 4.5c4.638 0 8.573 3.007 9.963 7.178.07.207.07.431 0 .639C20.577 16.49 16.64 19.5 12 19.5c-4.638 0-8.573-3.007-9.963-7.178z M15 12a3 3 0 11-6 0 3 3 0 016 0z",
"eye-off": "M3.98 8.223A10.477 10.477 0 001.934 12C3.226 16.338 7.244 19.5 12 19.5c.993 0 1.953-.138 2.863-.395M6.228 6.228A10.45 10.45 0 0112 4.5c4.756 0 8.773 3.162 10.065 7.498a10.522 10.522 0 01-4.293 5.774M6.228 6.228L3 3m3.228 3.228l3.65 3.65m7.894 7.894L21 21m-3.228-3.228l-3.65-3.65m0 0a3 3 0 10-4.243-4.243m4.242 4.242L9.88 9.88",
"cpu": "M8.25 3v1.5M4.5 8.25H3m18 0h-1.5M4.5 12H3m18 0h-1.5m-15 3.75H3m18 0h-1.5M8.25 19.5V21M12 3v1.5m0 15V21m3.75-18v1.5m0 15V21m-9-1.5h10.5a2.25 2.25 0 002.25-2.25V6.75a2.25 2.25 0 00-2.25-2.25H6.75A2.25 2.25 0 004.5 6.75v10.5a2.25 2.25 0 002.25 2.25zm.75-12h9v9h-9v-9z",
"box": "M21 7.5l-9-5.25L3 7.5m18 0l-9 5.25m9-5.25v9l-9 5.25M3 7.5l9 5.25M3 7.5v9l9 5.25m0-9v9",
"back": "M15 19l-7-7 7-7",
"lock": "M16.5 10.5V6.75a4.5 4.5 0 10-9 0v3.75m-.75 11.25h10.5a2.25 2.25 0 002.25-2.25v-6.75a2.25 2.25 0 00-2.25-2.25H6.75a2.25 2.25 0 00-2.25 2.25v6.75a2.25 2.25 0 002.25 2.25z",
"logout": "M15.75 9V5.25A2.25 2.25 0 0013.5 3h-6a2.25 2.25 0 00-2.25 2.25v13.5A2.25 2.25 0 007.5 21h6a2.25 2.25 0 002.25-2.25V15M12 9l-3 3m0 0l3 3m-3-3h12.75",
"user": "M15.75 6a3.75 3.75 0 11-7.5 0 3.75 3.75 0 017.5 0zM4.5 20.25a7.5 7.5 0 0115 0",
"sparkles": "M9.813 15.904L9 18.75l-.813-2.846a4.5 4.5 0 00-3.09-3.09L2.25 12l2.846-.813a4.5 4.5 0 003.09-3.09L9 5.25l.813 2.846a4.5 4.5 0 003.09 3.09L15.75 12l-2.846.813a4.5 4.5 0 00-3.09 3.09z",
"list": "M8.25 6.75h12M8.25 12h12m-12 5.25h12M3.75 6.75h.007v.008H3.75V6.75zm.375 0a.375.375 0 11-.75 0 .375.375 0 01.75 0zM3.75 12h.007v.008H3.75V12zm.375 0a.375.375 0 11-.75 0 .375.375 0 01.75 0zm-.375 5.25h.007v.008H3.75v-.008zm.375 0a.375.375 0 11-.75 0 .375.375 0 01.75 0z",
"link": "M13.19 8.688a4.5 4.5 0 011.242 7.244l-4.5 4.5a4.5 4.5 0 01-6.364-6.364l1.757-1.757m13.35-.622l1.757-1.757a4.5 4.5 0 00-6.364-6.364l-4.5 4.5a4.5 4.5 0 001.242 7.244",
"signal": "M9.348 14.651a3.75 3.75 0 010-5.303m5.304 0a3.75 3.75 0 010 5.303m-7.425 2.122a6.75 6.75 0 010-9.546m9.546 0a6.75 6.75 0 010 9.546M5.106 18.894c-3.808-3.808-3.808-9.98 0-13.789m13.788 0c3.808 3.808 3.808 9.981 0 13.79M12 12h.008v.007H12V12zm.375 0a.375.375 0 11-.75 0 .375.375 0 01.75 0z",
"info": "M11.25 11.25l.041-.02a.75.75 0 011.063.852l-.708 2.836a.75.75 0 001.063.853l.041-.021M21 12a9 9 0 11-18 0 9 9 0 0118 0zm-9-3.75h.008v.008H12V8.25z",
"shield": "M9 12.75L11.25 15 15 9.75m-3-7.036A11.959 11.959 0 013.598 6 11.99 11.99 0 003 9.749c0 5.592 3.824 10.29 9 11.623 5.176-1.332 9-6.03 9-11.622 0-1.31-.21-2.571-.598-3.751h-.152c-3.196 0-6.1-1.248-8.25-3.285z",
"chevron-down": "M19.5 8.25l-7.5 7.5-7.5-7.5",
"arrow-right": "M13.5 4.5L21 12m0 0l-7.5 7.5M21 12H3",
"terminal": "M6.75 7.5l3 2.25-3 2.25m4.5 0h3m-9 8.25h13.5A2.25 2.25 0 0021 18V6a2.25 2.25 0 00-2.25-2.25H5.25A2.25 2.25 0 003 6v12a2.25 2.25 0 002.25 2.25z",
"database": "M20.25 6.375c0 2.278-3.694 4.125-8.25 4.125S3.75 8.653 3.75 6.375m16.5 0c0-2.278-3.694-4.125-8.25-4.125S3.75 4.097 3.75 6.375m16.5 0v11.25c0 2.278-3.694 4.125-8.25 4.125s-8.25-1.847-8.25-4.125V6.375m16.5 0v3.75m-16.5-3.75v3.75m16.5 0v3.75C20.25 16.153 16.556 18 12 18s-8.25-1.847-8.25-4.125v-3.75m16.5 0c0 2.278-3.694 4.125-8.25 4.125s-8.25-1.847-8.25-4.125",
"archive": "M20.25 7.5l-.625 10.632a2.25 2.25 0 01-2.247 2.118H6.622a2.25 2.25 0 01-2.247-2.118L3.75 7.5M10 11.25h4M3.375 7.5h17.25c.621 0 1.125-.504 1.125-1.125v-1.5c0-.621-.504-1.125-1.125-1.125H3.375c-.621 0-1.125.504-1.125 1.125v1.5c0 .621.504 1.125 1.125 1.125z",
"calendar": "M6.75 3v2.25M17.25 3v2.25M3 18.75V7.5a2.25 2.25 0 012.25-2.25h13.5A2.25 2.25 0 0121 7.5v11.25m-18 0A2.25 2.25 0 005.25 21h13.5A2.25 2.25 0 0021 18.75m-18 0v-7.5A2.25 2.25 0 015.25 9h13.5A2.25 2.25 0 0121 11.25v7.5",
"folder": "M2.25 12.75V12A2.25 2.25 0 014.5 9.75h15A2.25 2.25 0 0121.75 12v.75m-8.69-6.44l-2.12-2.12a1.5 1.5 0 00-1.061-.44H4.5A2.25 2.25 0 002.25 6v12a2.25 2.25 0 002.25 2.25h15A2.25 2.25 0 0021.75 18V9a2.25 2.25 0 00-2.25-2.25h-5.379a1.5 1.5 0 01-1.06-.44z",
"sync": "M7.5 21L3 16.5m0 0L7.5 12M3 16.5h13.5m0-13.5L21 7.5m0 0L16.5 12M21 7.5H7.5",
"bell": "M14.857 17.082a23.848 23.848 0 005.454-1.31A8.967 8.967 0 0118 9.75v-.7V9A6 6 0 006 9v.75a8.967 8.967 0 01-2.312 6.022c1.733.64 3.56 1.085 5.455 1.31m5.714 0a24.255 24.255 0 01-5.714 0m5.714 0a3 3 0 11-5.714 0",
"download": "M3 16.5v2.25A2.25 2.25 0 005.25 21h13.5A2.25 2.25 0 0021 18.75V16.5M16.5 12L12 16.5m0 0L7.5 12m4.5 4.5V3",
"eject": "M3 16.5v2.25A2.25 2.25 0 005.25 21h13.5A2.25 2.25 0 0021 18.75V16.5m-13.5-9L12 3m0 0l4.5 4.5M12 3v13.5",
"restore": "M9 15L3 9m0 0l6-6M3 9h12a6 6 0 010 12h-3",
"menu": "M3.75 6.75h16.5M3.75 12h16.5m-16.5 5.25h16.5",
"search": "M21 21l-5.197-5.197m0 0A7.5 7.5 0 105.196 5.196a7.5 7.5 0 0010.607 10.607z",
"moon": "M21.752 15.002A9.718 9.718 0 0118 15.75c-5.385 0-9.75-4.365-9.75-9.75 0-1.33.266-2.597.748-3.752A9.753 9.753 0 003 11.25C3 16.635 7.365 21 12.75 21a9.753 9.753 0 009.002-5.998z",
"sun": "M12 3v2.25m6.364.386l-1.591 1.591M21 12h-2.25m-.386 6.364l-1.591-1.591M12 18.75V21m-4.773-4.227l-1.591 1.591M5.25 12H3m4.227-4.773L5.636 5.636M15.75 12a3.75 3.75 0 11-7.5 0 3.75 3.75 0 017.5 0z",
"usb": "M8.25 3v1.5M4.5 8.25H3m18 0h-1.5M4.5 12H3m18 0h-1.5m-15 3.75H3m18 0h-1.5M8.25 19.5V21M12 3v1.5m0 15V21m3.75-18v1.5m0 15V21m-9-1.5h10.5a2.25 2.25 0 002.25-2.25V6.75a2.25 2.25 0 00-2.25-2.25H6.75A2.25 2.25 0 004.5 6.75v10.5a2.25 2.25 0 002.25 2.25zm.75-12h9v9h-9v-9z",
"disk": "M5.25 14.25h13.5m-13.5 0a3 3 0 01-3-3m3 3a3 3 0 100 6h13.5a3 3 0 100-6m-16.5-3a3 3 0 013-3h13.5a3 3 0 013 3m-19.5 0a4.5 4.5 0 01.9-2.7L5.737 5.1a3.375 3.375 0 012.7-1.35h7.126c1.062 0 2.062.5 2.7 1.35l2.587 3.45a4.5 4.5 0 01.9 2.7m0 0a3 3 0 01-3 3m0 3h.008v.008h-.008v-.008zm0-6h.008v.008h-.008v-.008zm-3 6h.008v.008h-.008v-.008zm0-6h.008v.008h-.008v-.008z",
"desktop": "M9 17.25v1.007a3 3 0 01-.879 2.122L7.5 21h9l-.621-.621A3 3 0 0115 18.257V17.25m6-12V15a2.25 2.25 0 01-2.25 2.25H5.25A2.25 2.25 0 013 15V5.25m18 0A2.25 2.25 0 0018.75 3H5.25A2.25 2.25 0 003 5.25m18 0V12a2.25 2.25 0 01-2.25 2.25H5.25A2.25 2.25 0 013 12V5.25",
"chart": "M3 13.125C3 12.504 3.504 12 4.125 12h2.25c.621 0 1.125.504 1.125 1.125v6.75C7.5 20.496 6.996 21 6.375 21h-2.25A1.125 1.125 0 013 19.875v-6.75zM9.75 8.625c0-.621.504-1.125 1.125-1.125h2.25c.621 0 1.125.504 1.125 1.125v11.25c0 .621-.504 1.125-1.125 1.125h-2.25a1.125 1.125 0 01-1.125-1.125V8.625zM16.5 4.125c0-.621.504-1.125 1.125-1.125h2.25C20.496 3 21 3.504 21 4.125v15.75c0 .621-.504 1.125-1.125 1.125h-2.25a1.125 1.125 0 01-1.125-1.125V4.125z",
"eventlog": "M19.5 14.25v-2.625a3.375 3.375 0 00-3.375-3.375h-1.5A1.125 1.125 0 0113.5 7.125v-1.5a3.375 3.375 0 00-3.375-3.375H8.25m5.231 13.481L15 17.25m-4.5-15H5.625c-.621 0-1.125.504-1.125 1.125v16.5c0 .621.504 1.125 1.125 1.125h12.75c.621 0 1.125-.504 1.125-1.125V11.25a9 9 0 00-9-9zm3.75 11.625a2.625 2.625 0 11-5.25 0 2.625 2.625 0 015.25 0z",
"wrench": "M21.75 6.75a4.5 4.5 0 01-4.884 4.484c-1.076-.091-2.264.071-2.95.904l-7.152 8.684a2.548 2.548 0 11-3.586-3.586l8.684-7.152c.833-.686.995-1.874.904-2.95a4.5 4.5 0 016.336-4.486l-3.276 3.276a3.004 3.004 0 002.25 2.25l3.276-3.276c.256.565.398 1.192.398 1.852z",
"bolt": "M3.75 13.5l10.5-11.25L12 10.5h8.25L9.75 21.75 12 13.5H3.75z",
"printer": "M6.72 13.829c-.24.03-.48.062-.72.096m.72-.096a42.415 42.415 0 0110.56 0m-10.56 0L6.34 18m10.94-4.171c.24.03.48.062.72.096m-.72-.096L17.66 18m0 0l.229 2.523a1.125 1.125 0 01-1.12 1.227H7.231c-.662 0-1.18-.568-1.12-1.227L6.34 18m11.318 0h1.091A2.25 2.25 0 0021 15.75V9.456c0-1.081-.768-2.015-1.837-2.175a48.055 48.055 0 00-1.913-.247M6.34 18H5.25A2.25 2.25 0 013 15.75V9.456c0-1.081.768-2.015 1.837-2.175a48.041 48.041 0 011.913-.247m10.5 0a48.536 48.536 0 00-10.5 0m10.5 0V3.375c0-.621-.504-1.125-1.125-1.125h-8.25c-.621 0-1.125.504-1.125 1.125v3.659M18 10.5h.008v.008H18V10.5zm-3 0h.008v.008H15V10.5z",
"pulse": "M3 12h4l3-8 4 16 3-8h4",
};

// ---------- helpers ----------
const app = document.getElementById("app");
const esc = (v) => String(v ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);
const icon = (name, cls = "") => `<svg class="icon ${cls}" viewBox="0 0 24 24" aria-hidden="true"><path d="${ICONS[name] || ICONS.box}"/></svg>`;
const qs = (sel, root = document) => root.querySelector(sel);
const qsa = (sel, root = document) => [...root.querySelectorAll(sel)];
const enc = encodeURIComponent;
const NNBSP = " "; // narrow no-break space between a number and its unit
const nowSec = () => Math.floor(Date.now() / 1000);
const isNum = (v) => v !== null && v !== undefined && v !== "" && isFinite(v);
const int = (v) => (isFinite(v) ? Math.round(Number(v)) : 0); // API counts, safe to interpolate

function fmtBytes(n) {
  if (!n || !isFinite(n)) return "0 B";
  const u = ["B", "KiB", "MiB", "GiB", "TiB", "PiB"];
  let i = 0;
  while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
  return (n >= 100 || i === 0 ? n.toFixed(0) : n.toFixed(1)).replace(".", ",") + " " + u[i];
}
function fmtTime(ts, withYear) {
  if (!ts) return "—";
  const d = new Date(ts * 1000);
  const p = (x) => String(x).padStart(2, "0");
  return `${p(d.getDate())}.${p(d.getMonth() + 1)}.${withYear ? d.getFullYear() : ""} ${p(d.getHours())}:${p(d.getMinutes())}`; // "11.11. 21:09", not "11.11.21:09"
}
function fmtAgo(ts) {
  if (!ts) return "nie";
  const s = Math.round(Date.now() / 1000 - ts);
  if (s < 60) return "gerade eben";
  if (s < 3600) return `vor ${Math.round(s / 60)} Min.`;
  if (s < 86400) return `vor ${Math.round(s / 3600)} Std.`;
  const d = Math.round(s / 86400);
  return d === 1 ? "gestern" : `vor ${d} Tagen`;
}
// fmtSince: "seit 5 Min." for state changes and open alerts.
function fmtSince(ts) {
  if (!ts) return "";
  const s = Math.max(0, Math.round(Date.now() / 1000 - ts));
  if (s < 60) return "seit weniger als 1 Min.";
  if (s < 3600) return `seit ${Math.floor(s / 60)} Min.`;
  if (s < 86400) return `seit ${Math.floor(s / 3600)} Std.`;
  const d = Math.floor(s / 86400);
  return `seit ${d} ${d === 1 ? "Tag" : "Tagen"}`;
}
function fmtDur(a, b) {
  if (!a || !b) return "";
  const s = b - a;
  if (s < 60) return s + " s";
  if (s < 3600) return Math.round(s / 60) + " Min.";
  return (s / 3600).toFixed(1).replace(".", ",") + " Std.";
}
// fmtUptime: seconds as "3 Tage 4 Std." / "5 Std. 12 Min." / "7 Min.".
function fmtUptime(s) {
  s = Math.max(0, Math.round(s || 0));
  const d = Math.floor(s / 86400), h = Math.floor((s % 86400) / 3600), m = Math.floor((s % 3600) / 60);
  if (d) return `${d.toLocaleString("de-DE")} ${d === 1 ? "Tag" : "Tage"}${h ? ` ${h} Std.` : ""}`;
  if (h) return `${h} Std.${m ? ` ${m} Min.` : ""}`;
  if (m) return `${m} Min.`;
  return `${s} s`;
}
function fmtNum(v, max = 1) {
  if (!isNum(v)) return "—";
  return Number(v).toLocaleString("de-DE", { maximumFractionDigits: max });
}
const fmtPct = (v) => (isNum(v) ? fmtNum(v, Math.abs(v) < 10 ? 1 : 0) + NNBSP + "%" : "—");
// fmtVal formats a metric value by its unit (see DESIGN.md "Metrics").
function fmtVal(v, unit) {
  if (!isNum(v)) return "—";
  v = Number(v);
  switch (unit) {
    case "%": return fmtPct(v);
    case "B": return fmtBytes(v);
    case "B/s": return fmtBytes(v) + "/s";
    case "ms": return fmtNum(v, v < 10 ? 1 : 0) + NNBSP + "ms";
    case "s": return fmtUptime(v);
    case "d": { const n = Math.floor(v); return `${n.toLocaleString("de-DE")} ${n === 1 ? "Tag" : "Tage"}`; }
    case "min": return fmtNum(v, 0) + NNBSP + "Min.";
    case "1/s": return fmtNum(v, 2) + "/s";
    case "rpm": return fmtNum(v, 0) + NNBSP + "U/min";
    case "":
    case undefined:
    case null: return fmtNum(v, 2);
    default: return fmtNum(v, 1) + NNBSP + unit;
  }
}
function fmtSpeed(bps) {
  if (!bps) return "";
  if (bps >= 1e9) return fmtNum(bps / 1e9, 1) + " Gbit/s";
  if (bps >= 1e6) return fmtNum(bps / 1e6, 0) + " Mbit/s";
  return fmtNum(bps / 1e3, 0) + " kbit/s";
}
function pct(used, total) { return total ? Math.round((used * 100) / total) : 0; }
function usageBar(used, total) {
  if (!total) return `<div class="usage"><span class="track"></span><span class="pct">—</span></div>`;
  const p = pct(used, total);
  const cls = p >= 90 ? "bad" : p >= 75 ? "warn" : "";
  return `<div class="usage" title="${fmtBytes(used)} von ${fmtBytes(total)}"><span class="track"><span class="fill ${cls}" style="width:${p}%"></span></span><span class="pct">${p} %</span></div>`;
}
// pctBar draws a usage bar from a percentage (high = bad); levelBar the other way round (battery, toner).
// With a check state the colour follows that state (the configured thresholds) instead of the fixed limits.
function pctBar(p, title = "", low = false, st = "") {
  if (!isNum(p)) return `<div class="usage"><span class="track"></span><span class="pct">—</span></div>`;
  const w = Math.max(0, Math.min(100, p));
  const cls = st ? ({ crit: "bad", warn: "warn" }[st] || "") : low ? (p <= 10 ? "bad" : p <= 25 ? "warn" : "") : (p >= 90 ? "bad" : p >= 75 ? "warn" : "");
  return `<div class="usage"${title ? ` title="${esc(title)}"` : ""}><span class="track"><span class="fill ${cls}" style="width:${w.toFixed(1)}%"></span></span><span class="pct">${Math.round(p)}${NNBSP}%</span></div>`;
}
const levelBar = (p, title, st) => pctBar(p, title, true, st);
const pill = (text, tone = "", dot = false, pulse = false) => `<span class="pill ${tone} ${pulse ? "pulse" : ""}">${dot ? '<span class="d"></span>' : ""}${esc(text)}</span>`;
function lsGet(k) { try { return localStorage.getItem(k); } catch (e) { return null; } }
function lsSet(k, v) { try { localStorage.setItem(k, v); } catch (e) { /* ignore */ } }
// rid returns a random 6-character id for new network checks.
function rid() {
  const a = "abcdefghijklmnopqrstuvwxyz0123456789", b = new Uint8Array(6);
  crypto.getRandomValues(b);
  return [...b].map((x) => a[x % a.length]).join("");
}
function groupBy(list, keyFn) {
  const m = new Map();
  for (const x of list) { const k = keyFn(x); if (!m.has(k)) m.set(k, []); m.get(k).push(x); }
  return [...m.entries()];
}
const byName = (a, b) => String(a.name || "").localeCompare(String(b.name || ""), "de", { numeric: true });

// ---------- API ----------
async function api(method, path, body) {
  const opt = { method, headers: { "X-PK95": "1", ...(personActive() ? { "X-PK95-Active": "1" } : {}) }, credentials: "same-origin" };
  if (body !== undefined) { opt.headers["Content-Type"] = "application/json"; opt.body = JSON.stringify(body); }
  let res;
  try { res = await fetch(path, opt); } catch (e) { throw Object.assign(new Error("Server nicht erreichbar."), { network: true }); }
  let data = {};
  try { data = await res.json(); } catch (e) { /* empty */ }
  if (res.status === 401 && !path.startsWith("/api/login") && !path.startsWith("/api/setup") && !path.startsWith("/api/account")) {
    if (state.user) sessionEnded(); throw new Error(data.error || "Bitte anmelden.");
  }
  if (!res.ok) {
    const err = Object.assign(new Error(data.error || `Fehler ${res.status}`), { fields: data.fields || null, status: res.status });
    if (state.locked && res.status === 403) { err.told = true; toastLocked(err.message); } // public demo: the same answer everywhere
    throw err;
  }
  return data;
}
const GET = (p) => api("GET", p);
const POST = (p, b) => api("POST", p, b ?? {});
const PUT = (p, b) => api("PUT", p, b ?? {});
const DEL = (p) => api("DELETE", p);

// ---------- end of a sign-in ----------
// A sign-in ends after a time without use (and at the latest after a maximum duration).
// The pages poll in the background; only requests shortly after a click, key or scroll of
// the person carry X-PK95-Active and count as use.
let lastInput = Date.now();
for (const ev of ["pointerdown", "keydown", "wheel", "touchstart"]) addEventListener(ev, () => { lastInput = Date.now(); }, { capture: true, passive: true });
function personActive() { return Date.now() - lastInput < 60000; }
let sessionDlg = null;
function sessionEnded() {
  state.user = null; state.ov = null; state.expired = true;
  qsa("dialog[open]").forEach((d) => d.close());
  render();
}
async function checkSession() {
  if (!state.user) return;
  let s;
  try { s = await GET("/api/session"); } catch (e) { return; } // server away: the next round asks again
  if (!state.user) return;
  if (!s.user) return sessionEnded();
  const ss = s.session;
  if (ss && ss.left <= 120 && !(ss.max && state.maxWarned)) sessionWarning(ss);
  else if (sessionDlg && ss && ss.left > 120) sessionDlg.close();
}
setInterval(checkSession, 30000);
// After a sleeping laptop wakes up the interval may be late: ask at once.
document.addEventListener("visibilitychange", () => { if (document.visibilityState === "visible") checkSession(); });
const idleText = (m) => m === 60 ? "einer Stunde" : m > 60 ? `${m / 60} Stunden` : `${m} Minuten`;
function sessionWarning(ss) {
  const end = Date.now() + ss.left * 1000;
  if (sessionDlg) { sessionDlg.dataset.end = end; return; }
  if (ss.max) state.maxWarned = true;
  const d = sessionDlg = openDialog(`<div class="dlg-head"><span class="dlg-ic">${icon("clock")}</span><div class="grow">
      <div class="dlg-title">${ss.max ? "Anmeldung endet bald" : "Abmeldung wegen Inaktivität"}</div>
      <p class="dlg-text">${ss.max ? "Eine Anmeldung gilt nur begrenzt lange." : `Nach ${idleText(ss.idle_minutes)} ohne Benutzung endet die Anmeldung.`} Abmeldung in <b class="mono" data-left></b>.</p></div></div>
    <div class="dlg-foot" style="margin-top:20px"><button class="btn gray" type="button" data-out>Jetzt abmelden</button>${ss.max
      ? `<button class="btn" type="button" data-close>Verstanden</button>` : `<button class="btn" type="button" data-stay autofocus>Angemeldet bleiben</button>`}</div>`);
  d.dataset.end = end;
  const out = qs("[data-left]", d);
  const tick = () => {
    const left = Math.max(0, Math.round((Number(d.dataset.end) - Date.now()) / 1000));
    out.textContent = `${Math.floor(left / 60)}:${String(left % 60).padStart(2, "0")}`;
    if (left === 0) { clearInterval(timer); checkSession(); }
  };
  const timer = setInterval(tick, 1000);
  tick();
  d.addEventListener("close", () => { clearInterval(timer); sessionDlg = null; });
  const stay = qs("[data-stay]", d), close = qs("[data-close]", d);
  if (stay) stay.onclick = async () => { lastInput = Date.now(); stay.disabled = true; await GET("/api/session").catch(() => {}); d.close(); };
  if (close) close.onclick = () => d.close();
  qs("[data-out]", d).onclick = async () => { d.close(); await POST("/api/logout").catch(() => {}); state.user = null; state.ov = null; render(); };
}

// ---------- toasts ----------
// placeToasts moves the toasts into the topmost open dialog: a modal dialog covers everything outside and makes it inert.
function placeToasts() {
  const box = document.getElementById("toasts"), home = qsa("dialog[open]").pop() || document.body;
  if (box.parentNode !== home) home.appendChild(box);
  return box;
}
function toast(text, kind = "ok") {
  const box = placeToasts();
  const el = document.createElement("div");
  el.className = "toast " + (kind === "error" ? "error" : "");
  el.setAttribute("role", kind === "error" ? "alert" : "status");
  el.innerHTML = `<span class="tic">${icon(kind === "error" ? "warn" : "check")}</span><span class="tt">${esc(text)}</span><button type="button" aria-label="Schließen">${icon("x")}</button>`;
  el.querySelector("button").onclick = () => el.remove();
  box.appendChild(el);
  if (kind !== "error") setTimeout(() => el.remove(), 4000);
}
const toastErr = (e) => e.told || toast(e.message || String(e), "error");

// ---------- dialogs ----------
function openDialog(html, cls = "") {
  const d = document.createElement("dialog");
  d.className = cls;
  d.innerHTML = html;
  document.body.appendChild(d);
  const title = qs(".dlg-title", d);
  if (title) { title.id = "dlg-" + rid(); d.setAttribute("aria-labelledby", title.id); }
  d.addEventListener("close", () => { placeToasts(); setTimeout(() => d.remove(), 0); });
  d.showModal();
  placeToasts();
  return d;
}

function confirmDialog({ title, text = "", button = "Löschen", tone = "red", ic }) {
  return new Promise((resolve) => {
    const d = openDialog(`
      <div class="dlg-head"><span class="dlg-ic ${tone === "red" ? "red" : ""}">${icon(ic || (tone === "red" ? "trash" : "refresh"))}</span>
        <div class="grow"><div class="dlg-title">${esc(title)}</div>${text ? `<p class="dlg-text">${text}</p>` : ""}</div></div>
      <div class="dlg-foot" style="margin-top:20px"><button class="btn gray" data-r="0" type="button" autofocus>Abbrechen</button><button class="btn ${tone === "red" ? "red" : ""}" data-r="1" type="button">${esc(button)}</button></div>`);
    let result = false;
    qsa("[data-r]", d).forEach((b) => b.onclick = () => { result = b.dataset.r === "1"; d.close(); });
    d.addEventListener("close", () => resolve(result));
    qs('[data-r="0"]', d).focus();
  });
}

// field(spec) renders one form field. spec: {name, label, type, value, hint, options, required, placeholder, wide, mono, list, step, min, max}
function field(f) {
  const id = "f-" + f.name;
  const req = f.required ? '<span class="req" aria-hidden="true">*</span>' : "";
  const ph = f.placeholder ? ` placeholder="${esc(f.placeholder)}"` : "";
  const cls = f.mono ? ' class="mono"' : "";
  let input = "";
  switch (f.type) {
    case "select":
      input = `<select id="${id}" name="${f.name}">${(f.options || []).map((o) => {
        const [v, l, dis] = Array.isArray(o) ? o : [o, o];
        return `<option value="${esc(v)}" ${String(v) === String(f.value ?? "") ? "selected" : ""} ${dis ? "disabled" : ""}>${esc(l)}</option>`;
      }).join("")}</select>`;
      break;
    case "checkbox":
      return `<div class="field ${f.wide ? "wide" : ""}" data-field="${f.name}"><label class="check"><input type="checkbox" id="${id}" name="${f.name}" ${f.value ? "checked" : ""}><span class="ct"><span>${esc(f.label)}</span>${f.hint ? `<small>${esc(f.hint)}</small>` : ""}</span></label><span class="err" hidden></span></div>`;
    case "radio":
      return `<div class="field wide" data-field="${f.name}">${f.label ? `<span class="fl">${esc(f.label)}${req}</span>` : ""}<div class="radio-cards">${(f.options || []).map(([v, l, h]) =>
        `<label class="radio-card"><input type="radio" name="${f.name}" value="${esc(v)}" ${String(v) === String(f.value) ? "checked" : ""}><span><b>${esc(l)}</b>${h ? `<small>${esc(h)}</small>` : ""}</span></label>`).join("")}</div><span class="err" hidden></span>${f.hint ? `<span class="hint">${esc(f.hint)}</span>` : ""}</div>`;
    case "textarea":
      input = `<textarea id="${id}" name="${f.name}"${ph}${cls} rows="${f.rows || 3}">${esc(f.value)}</textarea>`;
      break;
    case "html":
      return `<div class="field ${f.wide ? "wide" : ""}" data-field="${f.name || ""}">${f.html}</div>`;
    default:
      input = `<input type="${f.type || "text"}" id="${id}" name="${f.name}" value="${esc(f.value)}"${ph}${cls} ${f.autocomplete ? `autocomplete="${f.autocomplete}"` : 'autocomplete="off"'} ${f.min !== undefined ? `min="${f.min}"` : ""} ${f.max !== undefined ? `max="${f.max}"` : ""} ${f.step !== undefined ? `step="${f.step}"` : ""} ${f.list ? `list="${f.list}"` : ""} spellcheck="false">`;
  }
  if (f.button) input = `<div class="inline">${input}<button type="button" class="btn gray" data-fbtn="${f.name}">${esc(f.button)}</button></div>`;
  return `<div class="field ${f.wide ? "wide" : ""}" data-field="${f.name}"><label class="fl" for="${id}">${esc(f.label)}${req}</label>${input}${f.hint ? `<span class="hint">${f.hintHTML ? f.hint : esc(f.hint)}</span>` : ""}<span class="err" hidden></span></div>`;
}

function formValues(root) {
  const v = {};
  qsa("input, select, textarea", root).forEach((el) => {
    if (!el.name) return;
    if (el.type === "checkbox") v[el.name] = el.checked;
    else if (el.type === "radio") { if (el.checked) v[el.name] = el.value; }
    else if (el.type === "number") v[el.name] = el.value === "" ? 0 : Number(el.value);
    else v[el.name] = el.value;
  });
  return v;
}

function showErrors(root, err) {
  qsa(".err", root).forEach((e) => { e.hidden = true; e.textContent = ""; });
  qsa("[aria-invalid]", root).forEach((e) => e.removeAttribute("aria-invalid"));
  const box = qs(".form-error", root);
  if (box) { box.hidden = true; box.textContent = ""; }
  if (!err || err.told) return;
  let shown = false;
  if (err.fields) {
    for (const [k, msg] of Object.entries(err.fields)) {
      const f = qs(`[data-field="${CSS.escape(k)}"]`, root);
      if (!f) continue;
      const e = qs(".err", f);
      if (!e) continue;
      e.textContent = msg; e.hidden = false; shown = true;
      const inp = qs("input, select, textarea", f);
      if (inp) inp.setAttribute("aria-invalid", "true");
    }
  }
  if (!shown || !err.fields) { if (box) { box.textContent = err.message; box.hidden = false; } else toastErr(err); }
  else if (box && Object.keys(err.fields).some((k) => !qs(`[data-field="${CSS.escape(k)}"]`, root))) { box.textContent = Object.values(err.fields).join(" "); box.hidden = false; }
  const first = qs('[aria-invalid="true"]', root);
  if (first) { const sec = first.closest("details"); if (sec) sec.open = true; }
}
// stripErr removes the section prefix ("notify.", "general." …) so errors of PUT /api/settings
// land at the plain field names of the section forms.
function stripErr(err, prefix) {
  if (!err || !err.fields) return err;
  const f = {};
  for (const [k, v] of Object.entries(err.fields)) f[k.startsWith(prefix + ".") ? k.slice(prefix.length + 1) : k] = v;
  return Object.assign(new Error(err.message), { fields: f, status: err.status });
}

// formDialog opens a dialog with fields; submit(values, dialog) may throw (field errors are shown).
function formDialog({ title, text, ic = "pencil", tone = "", fields, submit, button = "Speichern", cls = "wide", extra = "", onMount, extraButtons = "" }) {
  const d = openDialog(`
    <form method="dialog" novalidate>
      <div class="dlg-head"><span class="dlg-ic ${tone}">${icon(ic)}</span><div class="grow"><div class="dlg-title">${esc(title)}</div>${text ? `<p class="dlg-text">${text}</p>` : ""}</div></div>
      <div class="dlg-body"><div class="form-error" hidden></div><div class="form-grid">${fields.map(field).join("")}</div>${extra}</div>
      <div class="dlg-foot">${extraButtons}<span class="spacer"></span><button class="btn gray" type="button" data-cancel>Abbrechen</button><button class="btn ${tone === "red" ? "red" : ""}" type="submit">${esc(button)}</button></div>
    </form>`, cls);
  const form = qs("form", d);
  qs("[data-cancel]", d).onclick = () => d.close();
  form.onsubmit = async (e) => {
    e.preventDefault();
    const btn = qs('button[type="submit"]', d);
    btn.disabled = true;
    const old = btn.innerHTML;
    btn.innerHTML = `<span class="spinner"></span> ${esc(button)}`;
    try {
      showErrors(d, null);
      const r = await submit(formValues(form), d);
      if (r !== false) d.close();
    } catch (err) { showErrors(d, err); }
    finally { btn.disabled = false; btn.innerHTML = old; }
  };
  const first = qs("input:not([type=hidden]):not([type=checkbox]):not([type=radio]), select, textarea", d);
  if (first) first.focus();
  if (onMount) onMount(d);
  return d;
}

async function run(btn, fn, okText) {
  if (btn) { btn.disabled = true; btn.dataset.html = btn.innerHTML; btn.innerHTML = `<span class="spinner"></span>` + (btn.classList.contains("ib") ? "" : " " + btn.textContent.trim()); }
  try { const r = await fn(); if (okText) toast(okText); return r; }
  catch (e) { toastErr(e); }
  finally { if (btn && btn.isConnected) { btn.disabled = false; btn.innerHTML = btn.dataset.html; } }
}

function codeBlock(text) {
  return `<div class="code"><pre>${esc(text)}</pre><button class="ib" type="button" title="Kopieren" aria-label="Kopieren" data-copy="${esc(text)}">${icon("copy")}</button></div>`;
}
function bindCopy(root) {
  qsa("[data-copy]", root).forEach((b) => b.onclick = async () => {
    try { await navigator.clipboard.writeText(b.dataset.copy); toast("Kopiert."); }
    catch (e) { toast("Kopieren nicht möglich – bitte markieren und kopieren.", "error"); }
  });
}
const loadingPanel = () => `<div class="panel flex"><span class="spinner"></span> Lade …</div>`;

// ==================================================================================================
// PK95 Patch – everything below is specific to this app.
// ==================================================================================================

// ---------- labels ----------
const HSTATE = {
  ok: ["Aktuell", "green"], updates: ["Updates offen", "blue"], security: ["Sicherheitsupdates", "amber"],
  error: ["Fehler", "rose"], offline: ["Offline", "rose"], new: ["Noch nicht geprüft", ""], disabled: ["Deaktiviert", ""],
  eol: ["Ohne Support", "rose"],
};
const HTONE = { ok: "st-ok", updates: "st-maintenance", security: "st-warn", error: "st-crit", offline: "st-crit", eol: "st-crit" };
const HRANK = { error: 5, offline: 5, security: 4, eol: 3, updates: 2, new: 1, ok: 0, disabled: -1 };
const HOOKPH = [["pre-upgrade", "Vor Installation"], ["post-upgrade", "Nach Installation"], ["pre-reboot", "Vor Neustart"]];
const MODES = { off: ["Nur melden", ""], security: ["Sicherheitsupdates", "blue"], all: ["Alle Updates", "green"] };
const KIND = { scan: "Prüfung", upgrade: "Installation", reboot: "Neustart", restart: "Dienste neu starten", pve: "Proxmox", "release-check": "Upgrade-Prüfung", release: "Versions-Upgrade", hold: "Paketsperre", docker: "Container-Update", app: "Anwendungs-Update" };
const KIND_IC = { scan: "search", upgrade: "download", reboot: "power", restart: "refresh", pve: "sync", "release-check": "search", release: "rocket", hold: "lock", docker: "apps", app: "globe" };
const JSTATE = { queued: ["Wartet", ""], running: ["Läuft", "blue"], ok: ["Erfolgreich", "green"], failed: ["Fehlgeschlagen", "rose"], canceled: ["Abgebrochen", ""] };
const SEVL = { critical: ["Kritisch", "rose"], high: ["Hoch", "rose"], medium: ["Mittel", "amber"], low: ["Niedrig", "blue"], unknown: ["Unbewertet", ""] };
const SRANK = { critical: 5, high: 4, medium: 3, low: 2, unknown: 1 };
const EOLS = { supported: ["Unterstützt", "green"], security: ["Nur noch Sicherheitsfixes", "blue"], soon: ["Support endet bald", "amber"], eol: ["End of Life", "rose"], distro: ["Über Distribution", "green"] };
const TRANSPORT = { agent: "Agent", ssh: "SSH", demo: "Demo" };
const DAYS = ["So", "Mo", "Di", "Mi", "Do", "Fr", "Sa"];
const DAY_ORDER = [1, 2, 3, 4, 5, 6, 0];

const hostPill = (s) => { const [l, t] = HSTATE[s] || HSTATE.new; return pill(l, t, true); };
const jobPill = (s) => { const [l, t] = JSTATE[s] || [s, ""]; return pill(l, t, true, s === "running"); };
const sevPill = (s, score) => { const [l, t] = SEVL[s] || SEVL.unknown; return `<span class="pill ${t}${s === "critical" ? " sev-crit" : ""}" title="${score ? "CVSS " + esc(fmtNum(score)) : ""}">${esc(l)}${score ? ` <span class="sev-score">${esc(fmtNum(score))}</span>` : ""}</span>`; };
const modePill = (m) => { const [l, t] = MODES[m] || MODES.off; return pill(l, t); };
function eolTip(e) {
  const up = e.upstream_eol === "true" ? "Upstream-Support ist beendet." : e.upstream_eol ? `Upstream-Support ${e.upstream_state === "eol" ? "endete" : "endet"} am ${fmtDate(e.upstream_eol)}.` : "";
  if (e.via === "os") return `Ohne Support, weil das Betriebssystem keinen mehr hat${e.eol ? ` (seit ${fmtDate(e.eol)})` : ""}. ${up}`;
  if (e.via === "distro") return `Paket aus dem Archiv der Distribution: Sicherheitsfixes kommen von der Distribution${e.eol ? ` bis ${fmtDate(e.eol)}` : ""}. ${up}`;
  if (e.state === "eol") return `Support endete ${e.eol ? "am " + fmtDate(e.eol) : ""} (Upstream, Paket aus Fremdquelle).`;
  return e.eol ? `Support bis ${fmtDate(e.eol)} (Upstream${e.via === "upstream" ? ", Paket aus Fremdquelle" : ""}).` : "";
}
const eolPill = (e) => { if (!e || !EOLS[e.state]) return '<span class="muted">—</span>'; const [l, t] = EOLS[e.state];
  return `<span title="${esc(eolTip(e))}">${pill(l, t)}</span>`; };
const eolSub = (e) => (!e ? "" : e.state === "eol" ? (e.eol ? `<div class="t-sub">seit ${esc(fmtDate(e.eol))}${e.via === "os" ? " (mit dem OS)" : ""}</div>` : "") :
  `${e.eol ? `<div class="t-sub">bis ${esc(fmtDate(e.eol))}</div>` : ""}${e.via === "distro" && e.upstream_state === "eol" ? '<div class="t-sub">Upstream beendet</div>' : ""}`);
const fmtDate = (s) => { const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(String(s || "")); return m ? `${m[3]}.${m[2]}.${m[1]}` : String(s || ""); };
const plural = (n, one, many) => `${n} ${n === 1 ? one : many}`;
// nameList: "a, b, c und 4 weitere" for the dialogs of bulk actions (plain text; never "und 1 weitere")
const nameList = (names, max = 8) => names.length <= max + 1 ? names.join(", ") : `${names.slice(0, max).join(", ")} und ${names.length - max} weitere`;
function addMin(hhmm, min) { const [h, m] = String(hhmm || "0:0").split(":").map(Number); const t = (h * 60 + m + min) % 1440; return `${String(Math.floor(t / 60)).padStart(2, "0")}:${String(t % 60).padStart(2, "0")}`; }
function windowText(g) {
  const days = !g.days || !g.days.length ? "täglich" : DAY_ORDER.filter((d) => g.days.includes(d)).map((d) => DAYS[d]).join(", ");
  return `${days} ${g.start}–${addMin(g.start, g.duration)} Uhr`;
}
function fmtNext(ts) {
  if (!ts) return "—";
  const d = new Date(ts * 1000), now = new Date();
  const p = (x) => String(x).padStart(2, "0");
  const same = (a, b) => a.toDateString() === b.toDateString();
  const tomorrow = new Date(now.getTime() + 86400000);
  const day = same(d, now) ? "heute" : same(d, tomorrow) ? "morgen" : `${DAYS[d.getDay()]} ${p(d.getDate())}.${p(d.getMonth() + 1)}.`;
  return `${day} ${p(d.getHours())}:${p(d.getMinutes())}`;
}
// vulnBadge: the counts are the fixable findings (an update closes them); findings without a
// fix follow muted ("7 ohne Fix") – they do not make a patched server look unpatched.
const vulnBadge = (v) => {
  if (!v) return '<span class="muted">—</span>';
  const parts = [], rest = int(v.medium) + int(v.low) + int(v.unknown);
  const open = int(v.open_critical) + int(v.open_high);
  if (v.critical) parts.push(`<span class="vb crit" title="Kritisch, per Update behebbar">${int(v.critical)}</span>`);
  if (v.high) parts.push(`<span class="vb high" title="Hoch, per Update behebbar">${int(v.high)}</span>`);
  if (rest) parts.push(`<span class="vb rest" title="${int(v.medium)} mittel, ${int(v.low)} niedrig, ${int(v.unknown)} unbewertet – per Update behebbar">+${rest}</span>`);
  const tip = `Per Update behebbar: ${int(v.critical)} kritisch, ${int(v.high)} hoch, ${int(v.medium)} mittel, ${int(v.low)} niedrig, ${int(v.unknown)} unbewertet.` +
    ` Ohne Fix: ${int(v.open)}, davon ${int(v.open_critical)} kritisch und ${int(v.open_high)} hoch (die Distribution hat noch keinen Fix oder stuft sie als unwichtig ein).`;
  const openTag = open ? `<span class="vb-open">${open} ohne Fix</span>` : "";
  if (!parts.length) return `<span class="vbs" title="${esc(tip)}"><span class="muted small">keine behebbaren</span>${openTag}</span>`;
  return `<span class="vbs" title="${esc(tip)}">${parts.join("")}${openTag}</span>`;
};
// vulnInfo: without a complete lookup "none" would be wrong – earlier findings stay visible beside the note
const vulnInfo = (v, assessed) => assessed ? vulnBadge(v) : `${v && int(v.critical) + int(v.high) + int(v.medium) + int(v.low) + int(v.unknown) ? vulnBadge(v) + " " : ""}<span class="muted small" title="Abgleich ausgeschaltet, noch nicht gelaufen, unvollständig oder für dieses System nicht verfügbar">nicht abgeglichen</span>`;
// swVulns turns the per-severity counts of a software entry into the shape vulnBadge reads.
const swVulns = (s) => {
  const all = s.counts || {}, fix = s.fix_counts || {};
  return { critical: int(fix.critical), high: int(fix.high), medium: int(fix.medium), low: int(fix.low), unknown: int(fix.unknown),
    open: Object.values(all).reduce((a, b) => a + int(b), 0) - Object.values(fix).reduce((a, b) => a + int(b), 0),
    open_critical: int(all.critical) - int(fix.critical), open_high: int(all.high) - int(fix.high) };
};
const VIRT = { lxc: "LXC-Container", docker: "Docker-Container", podman: "Podman-Container", "systemd-nspawn": "nspawn-Container", openvz: "OpenVZ-Container",
  kvm: "VM (KVM)", qemu: "VM (QEMU)", vmware: "VM (VMware)", microsoft: "VM (Hyper-V)", oracle: "VM (VirtualBox)", xen: "VM (Xen)" };
const virtLabel = (x) => (x.container ? VIRT[x.container] || `Container (${x.container})` : x.vm ? VIRT[x.vm] || `VM (${x.vm})` : "");

// ---------- state, router ----------
const state = { user: null, setup: false, version: "", instance: "", demo: false, locked: null, ov: null, ovAt: 0 };
let pageTimer = null;
let pageToken = 0;

const NAV = [
  { path: "/", label: "Übersicht", icon: "home" },
  { head: "Clients" },
  { path: "/hosts", label: "Clients", icon: "server" },
  { path: "/software", label: "Wichtige Pakete", icon: "box" },
  { path: "/vulns", label: "Sicherheitslücken", icon: "shield" },
  { path: "/containers", label: "Container", icon: "apps" },
  { path: "/packages", label: "Paketsuche", icon: "search" },
  { path: "/jobs", label: "Aufträge", icon: "list" },
  { path: "/proxmox", label: "Proxmox-Patchplan", icon: "sync" },
  { path: "/calendar", label: "Wartungskalender", icon: "calendar" },
  { path: "/events", label: "Ereignisse", icon: "eventlog" },
  { head: "Einrichtung" },
  { path: "/policies", label: "Update-Richtlinien", icon: "calendar" },
  { path: "/blocks", label: "Update-Sperren", icon: "lock" },
  { path: "/agents", label: "Agents & SSH", icon: "download" },
  { path: "/notifications", label: "Benachrichtigungen", icon: "bell" },
  { path: "/settings", label: "Einstellungen", icon: "cog" },
];

function go(path) {
  if (location.pathname + location.search + location.hash !== path) history.pushState({}, "", path);
  document.body.classList.remove("menu-open");
  render();
  window.scrollTo(0, 0);
}
window.addEventListener("popstate", render);
document.addEventListener("click", (e) => {
  const a = e.target.closest("a[data-go]");
  if (a && !e.metaKey && !e.ctrlKey && !e.shiftKey && e.button === 0) { e.preventDefault(); go(a.getAttribute("href")); }
});

function isDark() {
  const root = document.documentElement;
  return root.getAttribute("data-theme") ? root.getAttribute("data-theme") === "dark" : matchMedia("(prefers-color-scheme: dark)").matches;
}
function setTheme() {
  const next = isDark() ? "light" : "dark";
  document.documentElement.setAttribute("data-theme", next);
  lsSet("pk95patch-theme", next);
  qsa("[data-theme-icon]").forEach((el) => el.innerHTML = icon(isDark() ? "sun" : "moon"));
}

function shell() {
  const cur = location.pathname;
  const collapsed = lsGet("pk95patch-menu") === "collapsed";
  document.body.classList.toggle("collapsed", collapsed);
  app.innerHTML = `
    <nav class="topbar">
      <div class="left">
        <button class="bar-btn mobile-only" type="button" data-menu aria-label="Seitenleiste öffnen">${icon("menu")}</button>
        <button class="bar-btn desk-only" type="button" data-collapse aria-label="Menü ein- oder ausklappen" title="Menü ein- oder ausklappen">${icon("menu")}</button>
        <a href="/" data-go class="brand"><img src="/logo.svg" alt=""><span>PK95 Patch</span></a>
        <span class="tag inst-tag" data-inst ${state.instance ? "" : "hidden"}>${esc(state.instance)}</span>
        ${state.demo ? `<span class="tag" title="${state.locked ? "Beispieldaten" : "Simulierte Clients (PK95PATCH_DEMO=1)"}">Demo</span>` : ""}
      </div>
      <div class="right">
        <a class="bar-btn alert-ind" href="/jobs?state=active" data-go data-job-ind title="Laufende Aufträge" aria-label="Laufende Aufträge" hidden>${icon("sync")}<span class="alert-count"></span></a>
        <a class="bar-btn alert-ind" href="/hosts?filter=security" data-go data-sec-ind title="Clients mit Sicherheitsupdates" aria-label="Clients mit Sicherheitsupdates">${icon("shield")}<span class="alert-count" hidden></span></a>
        <button class="bar-btn" type="button" data-theme-icon title="Zwischen hellem und dunklem Erscheinungsbild wechseln" aria-label="Erscheinungsbild wechseln">${icon(isDark() ? "sun" : "moon")}</button>
        <span class="user-chip"><span class="avatar">${esc((state.user || "?").slice(0, 2))}</span><span class="uname">${esc(state.user)}</span></span>
        <button class="bar-btn" type="button" data-logout title="Abmelden" aria-label="Abmelden">${icon("logout")}</button>
      </div>
    </nav>
    <div class="scrim" data-scrim></div>
    <aside class="sidebar" aria-label="Seitenleiste">
      <ul class="nav-list">
        ${NAV.map((n) => n.head ? `<li class="nav-head">${esc(n.head)}</li>` :
          `<li><a class="nav-link" href="${n.path}" data-go ${navOn(n.path, cur) ? 'aria-current="page"' : ""}>${icon(n.icon)}<span>${esc(n.label)}</span></a></li>`).join("")}
      </ul>
      <a href="/settings" data-go class="side-foot" style="text-decoration:none">PK95 Patch v${esc(state.version)}</a>
    </aside>
    <main>${state.locked ? `<div class="demo-note" role="note">${icon("info")}<span><b>Demo</b>: Alle Daten sind Beispieldaten, nichts davon ist echt. Du kannst alles ansehen, Speichern und Ändern ist gesperrt.</span></div>` : ""}<div class="wrap" id="page"></div></main>`;
  qs("[data-menu]").onclick = () => document.body.classList.toggle("menu-open");
  qs("[data-scrim]").onclick = () => document.body.classList.remove("menu-open");
  qs("[data-collapse]").onclick = () => {
    const c = !document.body.classList.contains("collapsed");
    document.body.classList.toggle("collapsed", c);
    lsSet("pk95patch-menu", c ? "collapsed" : "open");
  };
  qs("[data-theme-icon]").onclick = setTheme;
  qs("[data-logout]").onclick = async () => { await POST("/api/logout").catch(() => {}); state.user = null; state.ov = null; render(); };
  pollOverview();
}
const navOn = (p, cur) => cur === p || (p !== "/" && cur.startsWith(p));

function setInstance(name) {
  state.instance = name || "";
  const t = qs("[data-inst]");
  if (t) { t.textContent = state.instance; t.hidden = !state.instance; }
  drawTitle();
}

// drawTitle names the browser tab: the app first, because a tab cuts off the end, then the page and the
// name of this instance. Without an argument the page stays the same.
function drawTitle(page = state.page) {
  state.page = page;
  document.title = ["PK95 Patch", page, state.instance].filter(Boolean).join(" - ");
}

// ---------- top bar indicators (overview polled every 15 s) ----------
let ovTimer = null;
async function loadOverview() {
  const r = await GET("/api/overview");
  state.ov = r; state.ovAt = Date.now();
  drawInd();
  return r;
}
async function pollOverview() {
  clearTimeout(ovTimer);
  if (!state.user || !qs("[data-sec-ind]")) return;
  if (Date.now() - state.ovAt > 10000) { try { await loadOverview(); } catch (e) { /* keep */ } }
  ovTimer = setTimeout(pollOverview, 15000);
}
function drawInd() {
  const o = state.ov;
  if (!o) return;
  const s = qs("[data-sec-ind]"), j = qs("[data-job-ind]");
  if (s) {
    const n = int(o.totals.security), c = qs(".alert-count", s);
    s.classList.toggle("warn", n > 0);
    c.hidden = !n; c.textContent = String(n);
    s.title = n ? `${plural(n, "Client", "Clients")} mit Sicherheitsupdates` : "Keine offenen Sicherheitsupdates";
  }
  if (j) {
    const n = (o.running || []).length;
    j.hidden = !n; qs(".alert-count", j).textContent = String(n);
    j.title = n ? `${plural(n, "Auftrag", "Aufträge")} laufen oder warten` : "";
  }
}

// toastLocked: the answer of the public demo to everything that would change something. It stands
// once and goes by itself.
function toastLocked(text) {
  qsa("#toasts [data-locked]").forEach((t) => t.remove());
  toast(text, "error");
  const box = qs("#toasts"), el = box.lastElementChild;
  el.dataset.locked = "";
  setTimeout(() => el.remove(), 5000);
}

function pageHead(title, sub = "", actions = "", back = null) {
  return `<div class="page-head"><div style="min-width:0">${back ? `<a class="back" href="${back[0]}" data-go>${icon("back")}${esc(back[1])}</a>` : ""}<h1>${title}</h1>${sub ? `<div class="sub">${sub}</div>` : ""}</div>${actions ? `<div class="actions">${actions}</div>` : ""}</div>`;
}
const empty = (title, text = "", action = "", ic = "archive") => `<div class="empty">${icon(ic)}${title ? `<b>${esc(title)}</b>` : ""}${text ? `<p>${text}</p>` : ""}${action}</div>`;
const callout = (tone, title, text, actions = "") => `<div class="callout ${tone}"><div class="ct"><div class="ch">${esc(title)}</div><div class="cb">${text}</div></div>${actions ? `<div class="flex">${actions}</div>` : ""}</div>`;
const stat = (label, v, sub, cls) => `<div class="panel rp-stat ${cls}"><div class="rp-stat-l">${esc(label)}</div><div class="rp-stat-v">${v}</div><div class="t-sub">${sub}</div></div>`;

function bindRowLinks(root) {
  qsa("[data-href]", root).forEach((row) => row.onclick = (e) => {
    if (e.target.closest("button, a, input, label, select, textarea, summary") || String(getSelection() || "")) return;
    if (e.metaKey || e.ctrlKey) { window.open(row.dataset.href, "_blank", "noopener"); return; }
    go(row.dataset.href);
  });
}

const PAGES = {};
function route(p) {
  if (PAGES[p]) return PAGES[p];
  if (/^\/hosts\/[^/]+$/.test(p)) return PAGES["/hosts/:id"];
  const tabbed = ["/settings", "/notifications"].find((k) => p.startsWith(k + "/"));
  if (tabbed) return PAGES[tabbed];
  return PAGES["/"];
}

async function render() {
  clearTimeout(pageTimer);
  pageToken++;
  if (!state.user) {
    try {
      const s = await GET("/api/session");
      state.setup = s.setup; state.version = s.version || ""; state.user = s.user || null; state.demo = !!s.demo; state.locked = s.public_demo || null; state.passkeys = !!s.passkeys;
      setInstance(s.instance);
    } catch (e) {
      app.innerHTML = `<div class="sheet-page"><div class="sheet"><div class="sheet-body">${esc(e.message)}</div></div></div>`;
      return;
    }
  }
  if (!state.user) { clearTimeout(ovTimer); state.ov = null; state.ovAt = 0; document.body.classList.remove("collapsed"); return state.setup ? setupPage() : loginPage(); }
  if (!qs(".topbar")) shell();
  else qsa(".nav-link").forEach((a) => { if (navOn(a.getAttribute("href"), location.pathname)) a.setAttribute("aria-current", "page"); else a.removeAttribute("aria-current"); });
  const here = NAV.find((n) => n.path && (n.path === location.pathname || (n.path !== "/" && location.pathname.startsWith(n.path + "/"))));
  drawTitle(here ? here.label : "Übersicht");
  const el = qs("#page"), token = pageToken;
  try { await route(location.pathname)(el, token); }
  catch (e) { if (token === pageToken) el.innerHTML = pageHead("Fehler") + callout("red", "Die Seite konnte nicht geladen werden", esc(e.message)); }
}

// every re-runs fn every ms while the page is shown; ms may be a function (adaptive interval).
// A page has one loop: a new call replaces the old one, even while its fn still waits for an answer.
let pageLoop = 0;
function every(ms, token, fn) {
  if (token !== pageToken) return;
  clearTimeout(pageTimer);
  const loop = ++pageLoop, on = () => token === pageToken && loop === pageLoop;
  const wait = () => (typeof ms === "function" ? ms() : ms);
  const tick = async () => {
    if (!on()) return;
    try { await fn(); } catch (e) { /* keep last view */ }
    if (on()) pageTimer = setTimeout(tick, wait());
  };
  pageTimer = setTimeout(tick, wait());
}

// keepFocus runs draw, which rebuilds root, and gives the keyboard focus back to the same control
// (found by its data attributes or link; the position decides between equal ones).
function keepFocus(root, draw) {
  const a = document.activeElement;
  if (!a || a === root || !root.contains(a)) { draw(); return; }
  const key = (x) => [...x.attributes].filter((t) => /^(data-|href$|name$)/.test(t.name)).map((t) => `${t.name}=${t.value}`).join("|");
  const k = key(a), same = () => qsa(a.tagName, root).filter((x) => key(x) === k), i = same().indexOf(a);
  draw();
  const l = same(), x = l[i] || l[0];
  if (k && x) x.focus({ preventScroll: true });
}

// ---------- login & setup ----------
// The drawing beside the card (from the PK95 Core UI kit, dist/plans; not edited here): CSS shows the
// one that fits the theme, from 1024 px on.
const PLAN = ["patch", "patch-dark"].map((n) => `<img class="sheet-plan${n === "patch" ? "" : " dark"}" src="/plans/${n}.svg" alt="" loading="lazy" width="760" height="596">`).join("");
function sheet(title, body, foot) {
  drawTitle(title);
  return `<div class="sheet-page"><div class="sheet-grid"></div>
    <button class="bar-btn sheet-theme" type="button" data-theme-icon aria-label="Erscheinungsbild wechseln">${icon(isDark() ? "sun" : "moon")}</button>
    <div class="sheet"><div class="sheet-strip"><span>${esc(title)}</span><span>v${esc(state.version)}</span></div>
    <div class="sheet-body"><h1 class="sheet-brand"><img src="/logo.svg" alt=""><span>PK95 Patch</span></h1>${state.instance ? `<p class="muted" style="margin:-20px 0 24px">${esc(state.instance)}</p>` : ""}${body}</div>
    ${foot ? `<div class="sheet-foot">${foot}</div>` : ""}</div>${PLAN}</div>`;
}
// ---------- passkeys (WebAuthn) ----------
const b64dec = (s) => Uint8Array.from(atob(s.replace(/-/g, "+").replace(/_/g, "/")), (c) => c.charCodeAt(0));
const b64enc = (buf) => btoa(Array.from(new Uint8Array(buf), (b) => String.fromCharCode(b)).join("")).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
// passkeyBlock: why this browser cannot use passkeys here ("" = it can).
function passkeyBlock() {
  if (/^[\d.]+$|^\[/.test(location.hostname)) return "Passkeys brauchen einen Namen in der Adresszeile (z. B. patch.example.de) – mit einer IP-Adresse gehen sie nicht.";
  if (!window.isSecureContext) return "Passkeys brauchen HTTPS – diese Seite ist über HTTP geöffnet.";
  if (!window.PublicKeyCredential || !navigator.credentials) return "Dieser Browser unterstützt keine Passkeys.";
  return "";
}
function passkeyError(e) {
  if (!(e instanceof DOMException)) return e;
  if (e.name === "InvalidStateError") return new Error("Auf diesem Gerät bzw. in diesem Passwortmanager gibt es schon einen Passkey für dieses Konto.");
  if (e.name === "NotAllowedError" && !/certificate/i.test(e.message)) return new Error("Abgebrochen oder Zeit abgelaufen.");
  if (e.name === "NotAllowedError" || e.name === "SecurityError") return new Error("Der Browser erlaubt hier keine Passkeys – dafür braucht die Adresse ein gültiges (nicht selbst signiertes) Zertifikat.");
  return new Error(`Passkey nicht möglich: ${e.message}`);
}
async function passkeyLogin() {
  const o = await POST("/api/login/passkey/begin");
  let c;
  try { c = await navigator.credentials.get({ publicKey: { challenge: b64dec(o.challenge), timeout: o.timeout, userVerification: "required" } }); }
  catch (e) { throw passkeyError(e); }
  const a = c.response;
  return POST("/api/login/passkey", { id: b64enc(c.rawId), client_data: b64enc(a.clientDataJSON), auth_data: b64enc(a.authenticatorData), signature: b64enc(a.signature), user_handle: a.userHandle ? b64enc(a.userHandle) : "" });
}
async function passkeyCreate(name, password) {
  const o = await POST("/api/account/passkeys/begin", { name, password });
  let c;
  try {
    c = await navigator.credentials.create({ publicKey: { challenge: b64dec(o.challenge), timeout: o.timeout, rp: { name: "PK95 Patch" },
      user: { id: b64dec(o.user_id), name: o.user, displayName: o.user }, pubKeyCredParams: o.algorithms.map((alg) => ({ type: "public-key", alg })),
      excludeCredentials: o.exclude.map((id) => ({ type: "public-key", id: b64dec(id) })), attestation: "none",
      authenticatorSelection: { residentKey: "required", requireResidentKey: true, userVerification: "required" } } });
  } catch (e) { throw passkeyError(e); }
  return POST("/api/account/passkeys", { name, client_data: b64enc(c.response.clientDataJSON), attestation: b64enc(c.response.attestationObject) });
}
function deviceName() {
  const ua = navigator.userAgent;
  return /iPhone/.test(ua) ? "iPhone" : /iPad/.test(ua) ? "iPad" : /Android/.test(ua) ? "Android-Gerät" : /Mac/.test(ua) ? "Mac" : /Windows/.test(ua) ? "Windows-PC" : /Linux/.test(ua) ? "Linux-PC" : "";
}
// passkeyPanel fills the panel on the settings page.
async function passkeyPanel(box) {
  if (state.locked) { // public demo: one account for everybody
    box.innerHTML = `<div class="panel-head"><div class="panel-title">Passkeys</div></div>${callout("", "In der Demo nicht möglich", "Sonst meldest du dich hier mit Fingerabdruck, Gesicht oder Geräte-PIN an statt mit dem Passwort.")}`;
    return;
  }
  const { passkeys: list } = await GET("/api/account/passkeys");
  const block = passkeyBlock();
  box.innerHTML = `<div class="panel-head"><div class="panel-title">Passkeys</div>${block ? "" : `<button class="btn gray sm" type="button" data-pk-add>${icon("plus")} Passkey hinzufügen</button>`}</div>
    <p class="panel-intro">Anmelden mit Fingerabdruck, Gesicht oder Geräte-PIN statt mit dem Passwort. Das Passwort funktioniert weiterhin.</p>
    ${block ? callout("yellow", "Hier nicht möglich", esc(block)) : ""}
    ${list.length ? `<ul class="pk-list">${list.map((p) => `<li>${icon("key")}<div class="grow"><b>${esc(p.name)}</b><div class="t-sub">${p.last_used ? `zuletzt benutzt ${esc(fmtAgo(p.last_used))}` : "noch nicht benutzt"}, angelegt am ${esc(fmtTime(p.created, true))}${p.origin === location.origin ? "" : `<br>gilt nur für ${esc(p.origin)}`}</div></div>
      <button class="ib gray" type="button" data-pk-del="${p.id}" title="Entfernen" aria-label="Passkey ${esc(p.name)} entfernen">${icon("trash")}</button></li>`).join("")}</ul>` : block ? "" : `<p class="muted small" style="margin:0">Noch kein Passkey eingerichtet.</p>`}`;
  const add = qs("[data-pk-add]", box);
  if (add) add.onclick = () => formDialog({
    title: "Passkey hinzufügen", ic: "key", cls: "", button: "Weiter", text: "Danach fragt dein Browser, wo der Passkey gespeichert wird – auf diesem Gerät, im Passwortmanager oder auf einem Sicherheitsschlüssel.",
    fields: [{ name: "name", label: "Name", value: deviceName(), wide: true, placeholder: "z. B. MacBook", hint: "Damit du ihn später wiedererkennst." },
      { name: "password", label: "Aktuelles Passwort", type: "password", autocomplete: "current-password", wide: true }],
    submit: async (v) => { await passkeyCreate(v.name, v.password); toast("Passkey hinzugefügt."); passkeyPanel(box).catch(toastErr); },
  });
  qsa("[data-pk-del]", box).forEach((b) => b.onclick = async () => {
    const p = list.find((x) => String(x.id) === b.dataset.pkDel);
    if (await confirmDialog({ title: `Passkey „${p.name}“ entfernen?`, text: "Damit ist dann keine Anmeldung mehr möglich; alle anderen Geräte werden abgemeldet. Im Passwortmanager oder auf dem Gerät bleibt der Eintrag stehen – dort bitte selbst löschen.", button: "Entfernen" }))
      run(b, async () => { await DEL(`/api/account/passkeys/${p.id}`); await passkeyPanel(box); }, "Passkey entfernt.");
  });
}

function loginPage() {
  const pk = state.passkeys && !passkeyBlock();
  app.innerHTML = sheet("Anmeldung", `${state.expired ? `<div style="margin-bottom:16px">${callout("yellow", "Abgemeldet", "Die Anmeldung ist abgelaufen. Bitte neu anmelden.")}</div>` : ""}${state.locked ? `<p class="demo-note" data-demo-login>${icon("info")}<span>Demo-Modus: Benutzer <b>${esc(state.locked.user)}</b>, Passwort <b>${esc(state.locked.password)}</b></span></p>` : ""}<form novalidate>
      <div class="form-error" hidden></div>
      ${field({ name: "username", label: "Benutzername", autocomplete: "username" })}
      ${field({ name: "password", label: "Passwort", type: "password", autocomplete: "current-password" })}
      <button class="btn block" type="submit">Anmelden</button>
      ${pk ? `<button class="btn gray block" type="button" data-passkey>${icon("key")} Mit Passkey anmelden</button>` : ""}</form>`, "Updates für Linux- und Windows-Clients überwachen und automatisch installieren – mit Blick auf Sicherheitslücken und Support-Ende.");
  qs("[data-theme-icon]").onclick = setTheme;
  const form = qs("form"), pb = qs("[data-passkey]");
  qs("input", form).focus();
  if (pb) pb.onclick = async () => {
    const html = pb.innerHTML;
    showErrors(form, null);
    pb.disabled = true; pb.innerHTML = `<span class="spinner"></span> Warte auf den Passkey …`;
    try { const r = await passkeyLogin(); state.user = r.user; state.expired = false; state.maxWarned = false; lastInput = Date.now(); app.innerHTML = ""; render(); }
    catch (err) { pb.disabled = false; pb.innerHTML = html; showErrors(form, err); }
  };
  form.onsubmit = async (e) => {
    e.preventDefault();
    const v = formValues(form);
    try { const r = await POST("/api/login", v); state.user = r.user || v.username; state.expired = false; state.maxWarned = false; lastInput = Date.now(); app.innerHTML = ""; render(); }
    catch (err) { showErrors(form, err); }
  };
}
function setupPage() {
  app.innerHTML = sheet("Ersteinrichtung", `<form novalidate>
      <p class="muted" style="font-size:14px">Willkommen! Den <b>Einrichtungscode</b> findest du im Protokoll des Containers: <code>docker logs &lt;container&gt;</code> – oder in der Datei <code>setup-code</code> im Datenverzeichnis.</p>
      <div class="form-error" hidden></div>
      ${field({ name: "code", label: "Einrichtungscode", placeholder: "ABCD-EFGH", mono: true })}
      ${field({ name: "username", label: "Benutzername für dich", value: "admin", autocomplete: "username" })}
      ${field({ name: "password", label: "Passwort", type: "password", hint: "Mindestens 10 Zeichen.", autocomplete: "new-password" })}
      <button class="btn block" type="submit">Konto anlegen und starten</button></form>`, "Danach meldest du Clients über den Agent oder per SSH an und legst fest, wann Updates installiert werden.");
  qs("[data-theme-icon]").onclick = setTheme;
  const form = qs("form");
  qs("input", form).focus();
  form.onsubmit = async (e) => {
    e.preventDefault();
    const v = formValues(form);
    try { const r = await POST("/api/setup", v); state.user = r.user || v.username; state.setup = false; app.innerHTML = ""; history.replaceState({}, "", "/"); render(); }
    catch (err) { showErrors(form, err); }
  };
}

// ---------- shared building blocks ----------
const EVSEV = { info: ["Info", "blue"], warning: ["Warnung", "amber"], critical: ["Kritisch", "rose"] };
function eventRow(ev) {
  const [l, t] = EVSEV[ev.severity] || EVSEV.info;
  return `<div class="row"><span class="when" title="${esc(fmtTime(ev.ts, true))}">${esc(fmtTime(ev.ts))}</span>${pill(l, t)}<div class="grow"><div class="title"><b>${esc(ev.source)}</b> · ${esc(ev.title)}</div>${ev.body ? `<div class="body">${esc(ev.body)}</div>` : ""}</div></div>`;
}
function jobRow(j, withHost = true) {
  const when = j.ended || j.started || j.created;
  return `<button class="row task-row" type="button" data-job="${int(j.id)}"><span class="sdot ${j.state === "ok" ? "ok" : j.state === "failed" ? "error" : j.state === "running" ? "blue pulse" : ""}"></span>
    <div class="grow"><div class="title">${icon(KIND_IC[j.kind] || "list", "sm")} ${esc(KIND[j.kind] || j.kind)}${withHost ? ` · <b>${esc(j.host_name)}</b>` : ""}</div>
    <div class="t-sub">${esc(j.summary || (JSTATE[j.state] || [j.state])[0])} · ${esc(fmtAgo(when))}${j.trigger ? ` · ${esc(j.trigger)}` : ""}</div></div></button>`;
}
function bindJobs(root, after) {
  qsa("[data-job]", root).forEach((b) => b.onclick = (e) => {
    if (e.target.closest("a") && !e.target.closest("a").hasAttribute("data-job")) return; // the server link inside the row
    e.preventDefault(); e.stopPropagation(); jobDialog(Number(b.dataset.job), after);
  });
}

// jobDialog shows a job with its log and changes; it refreshes while the job runs.
async function jobDialog(id, after) {
  const d = openDialog(`<div class="dlg-head"><span class="dlg-ic">${icon("list")}</span><div class="grow"><div class="dlg-title">Auftrag #${int(id)}</div><p class="dlg-text">Lade …</p></div></div><div class="dlg-body" data-jb></div>
    <div class="dlg-foot"><span class="spacer"></span><button class="btn gray" type="button" data-cancel-job hidden>Auftrag abbrechen</button><button class="btn" type="button" data-close>Schließen</button></div>`, "wide job-dlg");
  qs("[data-close]", d).onclick = () => d.close();
  let timer = null, wasActive = false;
  d.addEventListener("close", () => { clearTimeout(timer); if (wasActive && after) after(); });
  const load = async () => {
    let j;
    clearTimeout(timer);
    try { j = await GET(`/api/jobs/${enc(id)}`); } catch (e) {
      if (!d.open) return;
      const again = e.network || e.status >= 500; // a restart of the server or its proxy: the job goes on
      qs(".dlg-text", d).textContent = e.message + (again ? " Neuer Versuch in wenigen Sekunden …" : "");
      if (again) timer = setTimeout(load, 5000);
      return;
    }
    if (!d.open) return;
    const active = j.state === "queued" || j.state === "running";
    wasActive = wasActive || active;
    qs(".dlg-title", d).innerHTML = `${esc(KIND[j.kind] || j.kind)} · ${esc(j.host_name)} ${jobPill(j.state)}`;
    qs(".dlg-text", d).textContent = j.summary || (active ? "Der Auftrag läuft …" : "");
    const p = j.params || {};
    const mode = j.kind === "upgrade" ? (p.mode === "packages" ? `Pakete: ${(p.packages || []).join(", ")}` : p.mode === "full" ? `Full-Upgrade${(p.remove || []).length ? ` · entfernt ${p.remove.join(", ")}` : ""}` : (MODES[p.mode] || [p.mode])[0]) + (p.exclude && p.exclude.length ? ` · ohne ${p.exclude.join(", ")}` : "") + (p.restart ? " · Dienste neu starten" : "") + (p.reboot ? " · Neustart falls nötig" : "") : j.kind === "restart" ? (p.units || []).join(", ") : j.kind === "docker" ? (p.targets || []).join(", ") : j.kind === "app" ? `${(p.targets || []).map(appTargetLabel).join(", ")} · ${p.action === "all" ? "mit Plugins, Themes bzw. Apps" : "nur die Anwendung selbst"}${p.backup ? " · AIO-Sicherung vorher" : ""}` : j.kind === "hold" ? `${p.action === "unhold" ? "Sperre aufheben" : "Sperren"}: ${(p.packages || []).join(", ")}` : j.kind === "release" || j.kind === "release-check" ? `${p.from} → ${p.to}${(p.disable || []).length ? ` · deaktiviert ${p.disable.join(", ")}` : ""}${p.reboot ? " · Neustart danach" : ""}` : "";
    const ch = j.changes || [];
    const oldLog = qs(".job-log", d);
    const follow = !oldLog || oldLog.scrollTop + oldLog.clientHeight >= oldLog.scrollHeight - 20; // the reader is at the end
    qs("[data-jb]", d).innerHTML = `<table class="kv">
        <tr><td>Auslöser</td><td>${esc(j.trigger || "—")}</td></tr>
        ${mode ? `<tr><td>Umfang</td><td>${esc(mode)}</td></tr>` : ""}
        <tr><td>Erstellt</td><td>${esc(fmtTime(j.created, true))}</td></tr>
        <tr><td>Gestartet</td><td>${j.started ? esc(fmtTime(j.started, true)) : '<span class="muted">wartet' + (j.state === "queued" ? " – SSH-Aufträge starten sofort, Agents holen ihn beim nächsten Kontakt ab" : "") + "</span>"}</td></tr>
        ${j.ended ? `<tr><td>Beendet</td><td>${esc(fmtTime(j.ended, true))} <span class="muted">(${esc(fmtDur(j.started || j.created, j.ended))})</span></td></tr>` : ""}
      </table>
      ${ch.length ? `<details class="job-changes" open><summary><b>${j.kind === "app" ? plural(ch.length, "Anwendung", "Anwendungen") : plural(ch.length, "Paket", "Pakete")} geändert</b></summary><div class="table-wrap"><table class="resp"><thead><tr><th>${j.kind === "app" ? "Anwendung" : "Paket"}</th><th>Vorher</th><th>Nachher</th></tr></thead><tbody>
        ${ch.map((c) => `<tr><td data-l="${j.kind === "app" ? "Anwendung" : "Paket"}" class="mono small">${esc(j.kind === "app" ? appTargetLabel(c.name) : c.name)}</td><td data-l="Vorher" class="mono small">${esc(c.from || "neu")}</td><td data-l="Nachher" class="mono small">${esc(c.to)}</td></tr>`).join("")}</tbody></table></div></details>` : ""}
      <div class="job-log-head"><b>Protokoll</b>${active ? ' <span class="spinner"></span>' : ""}</div>
      <pre class="job-log">${esc(j.output || (active ? "Noch keine Ausgabe – sie erscheint, sobald der Client etwas meldet." : "Keine Ausgabe."))}</pre>`;
    const logEl = qs(".job-log", d);
    if (active && follow) logEl.scrollTop = logEl.scrollHeight;
    const cb = qs("[data-cancel-job]", d);
    cb.hidden = j.state !== "queued";
    cb.onclick = () => run(cb, async () => { await POST(`/api/jobs/${enc(id)}/cancel`); await load(); }, "Auftrag abgebrochen.");
    clearTimeout(timer);
    if (active) timer = setTimeout(load, 2000);
  };
  await load();
}

// ---------- host actions ----------
async function scanHost(id, btn, after) {
  await run(btn, async () => { await POST(`/api/hosts/${enc(id)}/scan`); if (after) await after(); }, "Prüfung gestartet.");
}
const PVE_NAMES = { pve: "Proxmox VE", pbs: "Proxmox Backup Server" };
const pveGuests = (p) => [p.vms ? plural(p.vms, "VM", "VMs") : "", p.cts ? plural(p.cts, "Container", "Container") : ""].filter(Boolean).join(" und ");
const pveTasks = (p) => (p.tasks ? plural(p.tasks, "Aufgabe läuft", "Aufgaben laufen") : "");
// pveLabel: "Proxmox VE 8.2.7 · Cluster prod" for lists
const pveLabel = (p) => (!p ? "" : [`${PVE_NAMES[p.product] || "Proxmox"} ${p.version || ""}`.trim(), p.cluster ? `Cluster ${p.cluster}` : p.product === "pve" ? "Einzelknoten" : ""].filter(Boolean).join(" · "));
async function rebootHost(h, after) {
  const p = h.pve, os = h.os || {};
  // Windows warns signed-in users first (windowsCountdown on the server)
  let text = (os.id !== "windows" ? "Der Client startet in wenigen Sekunden neu." : os.variant === "workstation" ? "Angemeldete Benutzer bekommen eine Meldung, nach 5 Minuten startet der PC neu." : "Windows startet nach einer Minute Vorwarnung neu.") + " Danach prüft PK95 Patch ihn erneut.";
  if (p && p.unknown) {
    text = "<b>Proxmox hat bei der letzten Prüfung nicht geantwortet.</b> Ob Gäste oder Aufgaben laufen, ist unbekannt; der Neustart würde sie beenden. Sieh vorher auf dem Knoten nach." + (p.cluster ? " Nicht mehrere Knoten gleichzeitig neu starten (Quorum)." : "");
  } else if (p && p.product === "pbs") {
    text = "Proxmox Backup Server. " + (p.tasks ? `<b>Laut letzter Prüfung ${p.tasks === 1 ? "läuft 1 Aufgabe" : `laufen ${int(p.tasks)} Aufgaben`}</b> (Sicherung, Verify, Sync …) – sie werden abgebrochen und die betroffenen Sicherungen schlagen fehl. ` : "Laut letzter Prüfung laufen keine Aufgaben. ") + "Am besten außerhalb der Sicherungszeiten neu starten.";
  } else if (p && p.product === "pve") {
    text = `Proxmox-Knoten${p.cluster ? ` im Cluster „${esc(p.cluster)}“` : ""}. ` +
      (p.vms + p.cts ? `<b>Auf dem Knoten laufen ${esc(pveGuests(p))}</b> (Stand letzte Prüfung) – sie werden beim Neustart heruntergefahren bzw. per HA verschoben. Besser vorher migrieren. ` : "Laut letzter Prüfung laufen keine Gäste. ") +
      (p.cluster ? "Nicht mehrere Knoten gleichzeitig neu starten (Quorum)." : "");
  }
  if (!(await confirmDialog({ title: `${h.name} neu starten?`, text, button: "Neu starten", tone: "red", ic: "power" }))) return;
  try { await POST(`/api/hosts/${enc(h.id)}/reboot`); toast("Neustart beauftragt."); if (after) after(); } catch (e) { toastErr(e); }
}
// bulkRebootText: who restarts, and what stands against it on Proxmox (the server skips those nodes).
function bulkRebootText(hosts) {
  const win = hosts.filter((h) => h.os_id === "windows").length, pve = hosts.filter((h) => h.pve);
  const load = (h) => [h.pve.product === "pve" ? pveGuests(h.pve) : "", h.pve.tasks ? plural(h.pve.tasks, "Aufgabe", "Aufgaben") : ""].filter(Boolean).join(", ");
  return `<b>${esc(nameList(hosts.map((h) => h.name)))}</b><br>` +
    [win < hosts.length ? "Der Neustart beginnt in wenigen Sekunden." : "", win ? "Windows warnt angemeldete Benutzer vorher: PCs 5 Minuten, Windows Server eine Minute." : ""].filter(Boolean).join(" ") +
    (pve.length ? `<br><br><b>Proxmox:</b> ${esc(nameList(pve.map((h) => `${h.name} (${h.pve.unknown ? "Gäste und Aufgaben unbekannt" : load(h) ? "laufend: " + load(h) : "nichts läuft"})`)))}, Stand letzte Prüfung. ` +
      "PK95 Patch überspringt Knoten, auf denen Gäste oder Aufgaben laufen (oder das unbekannt ist), die zu Ceph gehören, deren Cluster kein Quorum hat oder in deren Cluster gerade ein anderer Knoten neu startet oder ein Patchplan läuft. Den Grund nennt die Meldung danach. Für ganze Cluster gibt es den Proxmox-Patchplan." : "");
}
// upgradeDialog: security / all / selected packages, optionally reboot afterwards.
function upgradeDialog(h, inv, selected, after) {
  const up = (inv && inv.upgradable) || [];
  const sec = up.filter((u) => u.security).length;
  const isPve = inv && inv.pve, isWin = inv && inv.os && inv.os.id === "windows";
  if (isWin) {
    const sw = up.filter((u) => u.origin !== "Treiber" && u.origin !== "Feature-Upgrade");
    const wopts = [["security", "Sicherheitsupdates", `${plural(sw.filter((u) => u.security).length, "Update", "Updates")}: Sicherheits-, kritische und Defender-Updates`],
      ["all", "Alle Updates", `${plural(sw.length, "Update", "Updates")}: auch .NET, optionale Qualitätsupdates und Programme über winget`]];
    if (selected && selected.length) wopts.push(["packages", "Nur die Auswahl", selected.join(", ")]);
    formDialog({
      title: `Updates installieren – ${h.name}`, ic: "download",
      text: "Windows Update sucht vorher neu. Treiber und Feature-Upgrades (neue Windows-Version) nur, wenn du sie in der Liste auswählst. Ausschlüsse der Richtlinie gelten auch hier (außer bei „Nur die Auswahl“).",
      fields: [
        { name: "mode", type: "radio", value: selected && selected.length ? "packages" : "security", options: wopts },
        { name: "reboot", type: "checkbox", wide: true, label: "Danach neu starten, wenn erforderlich", hint: inv.os.variant === "workstation" ? "Angemeldete Benutzer bekommen eine Meldung und 5 Minuten Zeit." : "Nach einer Minute Vorwarnung." },
      ],
      button: "Installieren",
      submit: async (v) => {
        await POST(`/api/hosts/${enc(h.id)}/upgrade`, { mode: v.mode, packages: v.mode === "packages" ? selected : [], reboot: v.reboot });
        toast("Installation beauftragt.");
        if (after) after();
      },
    });
    return;
  }
  const opts = [["security", "Nur Sicherheitsupdates", isPve ? "Nur Debian-Pakete – Proxmox-Pakete haben keine Security-Quelle" : `${plural(sec, "Paket", "Pakete")} laut letzter Prüfung`],
    ["all", isPve ? "Alle Updates (full-upgrade)" : "Alle Updates", isPve ? `${plural(up.length, "Paket", "Pakete")} – wie von Proxmox vorgeschrieben; bricht ab, wenn Proxmox-Pakete entfernt würden` : `${plural(up.length, "Paket", "Pakete")} laut letzter Prüfung`]];
  if (selected && selected.length) opts.push(["packages", "Nur die Auswahl", selected.join(", ")]);
  formDialog({
    title: `Updates installieren – ${h.name}`, ic: "download",
    text: "Die Paketlisten werden vorher aktualisiert. Ausschlüsse der Richtlinie gelten auch hier (außer bei „Nur die Auswahl“). Lokale Konfigurationsdateien bleiben erhalten.",
    fields: [
      { name: "mode", type: "radio", value: selected && selected.length ? "packages" : sec ? "security" : "all", options: opts },
      { name: "restart", type: "checkbox", wide: true, label: "Danach betroffene Dienste neu starten", value: !!(inv && inv.pkgmgr), hint: "Dienste, die noch die alten Bibliotheken nutzen (z. B. nginx nach einem OpenSSL-Update). Geschützte Dienste wie dbus oder Docker nie." },
      { name: "reboot", type: "checkbox", wide: true, label: "Danach neu starten, wenn erforderlich", hint: "Etwa nach einem neuen Kernel oder neuer C-Bibliothek." },
    ],
    button: "Installieren",
    submit: async (v) => {
      await POST(`/api/hosts/${enc(h.id)}/upgrade`, { mode: v.mode, packages: v.mode === "packages" ? selected : [], reboot: v.reboot, restart: v.restart });
      toast("Installation beauftragt.");
      if (after) after();
    },
  });
}

// ---------- Proxmox patch plans ----------
const PLANST = { running: ["Läuft", "blue"], paused: ["Angehalten", "amber"], done: ["Abgeschlossen", "green"], canceled: ["Abgebrochen", ""] };
const PSTEP = { scan: "Prüfen", upgrade: "Updates", noout: "Ceph noout", evacuate: "Gäste weg", reboot: "Neustart", back: "Zurück & gesund", return: "Gäste zurück", unnoout: "noout aus", done: "Fertig" };
const TOPO = { standalone: "Einzelknoten", two: "2-Knoten-Cluster", cluster: "Cluster" };
const planPill = (s) => { const [l, t] = PLANST[s] || [s, ""]; return pill(l, t, true, s === "running"); };
const gLabel = (g) => `${g.type === "lxc" ? "CT" : "VM"} ${int(g.id)}${g.name ? ` (${esc(g.name)})` : ""}`;
function planNodes(p) {
  return `<div class="plan-nodes">${(p.nodes || []).map((n, i) => `<span class="plan-node ${n.state}${i === p.current && (p.state === "running" || p.state === "paused") ? " cur" : ""}">${esc(n.name)}<small>${esc(n.state === "done" ? "fertig" : n.state === "pending" ? "wartet" : PSTEP[n.step] || n.step)}</small></span>`).join('<span class="plan-arrow">→</span>')}</div>`;
}
function nodeSteps(p, n) {
  const steps = ["scan", "upgrade", "noout", "evacuate", "reboot", "back", "return", "unnoout"]
    .filter((s) => (s !== "noout" && s !== "unnoout") || p.ceph).filter((s) => (s !== "evacuate" && s !== "return") || p.mode === "migrate");
  const idx = steps.indexOf(n.step);
  const cls = (k) => (n.state === "done" ? "ok" : n.state === "pending" ? "" : k < idx ? "ok" : k === idx ? (p.state === "paused" ? "bad" : p.state === "running" ? "cur" : "") : "");
  const moves = (n.moves || []).length ? `<div class="pr-moves">${n.moves.map((m) => `<span>${gLabel(m)} → ${esc(m.to)}${m.back ? " · zurück" : m.pending ? " …" : ""}</span>`).join("")}</div>` : "";
  return `<div class="plan-row ${esc(n.state)}"><div class="pr-name"><b>${esc(n.name)}</b><div class="t-sub">${esc(n.state === "done" ? n.result || "fertig" : n.state === "pending" ? "wartet" : "in Arbeit")}</div></div>
    <div class="pr-steps">${steps.map((s, k) => `<span class="pstep ${cls(k)}">${esc(PSTEP[s])}</span>`).join("")}</div>${moves}</div>`;
}

PAGES["/proxmox"] = async (el, token) => {
  const id = new URLSearchParams(location.search).get("plan");
  if (id) return planPage(el, token, id);
  el.innerHTML = pageHead("Proxmox-Patchplan", "Proxmox-VE-Knoten einen nach dem anderen aktualisieren und neu starten – mit Migration der Gäste auf andere Knoten oder ohne. Für Einzelknoten, 2-Knoten-Cluster mit Replikation und Cluster mit Ceph.") + `<div data-body>${loadingPanel()}</div>`;
  const load = async () => {
    const r = await GET("/api/pveplans");
    if (token !== pageToken) return false;
    const t = r.targets || [], plans = r.plans || [];
    const box = qs("[data-body]", el);
    keepFocus(box, () => { box.innerHTML = (!t.length ? `<div class="panel">${empty("Keine Proxmox-VE-Knoten", "Sobald ein Proxmox-VE-Knoten geprüft ist (Agent oder SSH), erscheint er hier – Knoten eines Clusters zusammengefasst.", "", "server")}</div>` :
      `<div class="plan-targets">${t.map((x) => `<div class="panel plan-target"><div class="panel-head"><div class="panel-title">${esc(x.title)}</div>${x.ceph ? pill("Ceph", "blue") : ""}</div>
        <div class="pt-body"><div class="muted small">${esc(TOPO[x.kind] || x.kind)}${x.kind !== "standalone" ? ` · ${int(x.nodes)} Knoten, ${int(x.hosts)} davon in PK95 Patch` : ""}</div>
        ${x.active ? `<a class="btn gray sm" href="/proxmox?plan=${enc(x.active)}" data-go>${icon("eye")} Laufenden Plan ansehen</a>` : `<button class="btn sm" type="button" data-plan="${esc(x.key)}">${icon("play")} Patchplan erstellen…</button>`}</div></div>`).join("")}</div>`) +
      `<div class="section-title" style="margin-top:24px">Pläne</div>` + (!plans.length ? `<div class="panel">${empty("Noch keine Patchpläne", "", "", "list")}</div>` :
      `<div class="panel flush"><div class="table-wrap"><table class="resp"><thead><tr><th>Zustand</th><th>Plan</th><th>Knoten</th><th>Gestartet</th></tr></thead><tbody>
      ${plans.map((p) => `<tr class="dt-row" data-href="/proxmox?plan=${enc(p.id)}" style="cursor:pointer"><td data-l="Zustand">${planPill(p.state)}</td>
        <td data-l="Plan"><a class="t-main row-main" href="/proxmox?plan=${enc(p.id)}" data-go>${esc(p.title)}</a><div class="t-sub">${p.mode === "migrate" ? "Gäste verschieben" : "ohne Verschieben"}${p.message ? " · " + esc(p.message) : ""}</div></td>
        <td data-l="Knoten">${planNodes(p)}</td><td data-l="Gestartet" class="small nowrap">${esc(fmtTime(p.created, true))}<div class="t-sub">${esc(p.by)}</div></td></tr>`).join("")}
      </tbody></table></div></div>`); });
    qsa("[data-plan]", el).forEach((b) => b.onclick = () => planDialog(t.find((x) => x.key === b.dataset.plan)));
    bindRowLinks(box);
    return plans.some((p) => p.state === "running");
  };
  let busy = await load();
  every(() => (busy ? 4000 : 20000), token, async () => { busy = await load(); });
};

async function planPage(el, token, id) {
  const load = async () => {
    const p = await GET(`/api/pveplans/${enc(id)}`);
    if (token !== pageToken) return null;
    const open = p.state === "running" || p.state === "paused";
    const ctrl = (p.state === "paused" ? `<button class="btn" type="button" data-pa="resume">${icon("play")} Fortsetzen</button><button class="btn gray" type="button" data-pa="skip">Schritt überspringen</button>` : "") +
      (open ? `<button class="btn gray" type="button" data-pa="cancel">${icon("stop")} Abbrechen</button>` : "");
    el.innerHTML = pageHead(esc(p.title), `${p.mode === "migrate" ? "Gäste verschieben" : "Ohne Verschieben"}${p.always ? ", immer neu starten" : ""} · gestartet ${esc(fmtTime(p.created, true))} von ${esc(p.by)}`, ctrl, ["/proxmox", "Proxmox-Patchplan"]) +
      (p.state === "paused" ? callout("yellow", "Plan angehalten", esc(p.message) + "<br>Ursache beheben, dann „Fortsetzen“ (wiederholt den Schritt) – oder den Schritt überspringen, wenn er von Hand erledigt ist.") : "") +
      (p.state === "canceled" && p.message ? callout("yellow", "Abgebrochen", esc(p.message)) : "") +
      `<div class="panel"><div class="panel-head"><div class="panel-title">Knoten</div>${planPill(p.state)}</div><div class="plan-steps">${(p.nodes || []).map((n) => nodeSteps(p, n)).join("")}</div></div>
       <div class="panel flush"><div class="panel-head"><div class="panel-title">Protokoll</div></div><div class="table-wrap"><table class="resp"><tbody>
       ${[...(p.log || [])].reverse().map((l) => `<tr><td class="small nowrap" data-l="Zeit">${esc(fmtTime(l.time, true))}</td><td data-l="Knoten" class="small nowrap">${esc(l.node || "")}</td><td data-l="" class="plog-${esc(l.level)}">${esc(l.text)}</td></tr>`).join("")}
       </tbody></table></div></div>`;
    qsa("[data-pa]", el).forEach((b) => b.onclick = async () => {
      const a = b.dataset.pa;
      if (a === "cancel" && !(await confirmDialog({ title: "Patchplan abbrechen?", text: "Ein laufender Auftrag läuft noch zu Ende, danach folgt kein weiterer Schritt. Bereits weg-migrierte Gäste bleiben, wo sie sind.", button: "Plan abbrechen", ic: "stop" }))) return;
      run(b, async () => { await POST(`/api/pveplans/${enc(id)}/${a}`); p0 = await load(); });
    });
    return p;
  };
  let p0 = await load();
  every(() => (p0 && p0.state === "running" ? 3000 : 15000), token, async () => { p0 = await load(); });
}

// planDialog: preview of a plan (mode, nodes and their order, migrations, what stands against it), then start.
function planDialog(t) {
  let mode = t.kind === "standalone" ? "inplace" : "migrate", always = false, pv = null, order = null, pick = new Set();
  const d = openDialog(`<form method="dialog" novalidate><div class="dlg-head"><span class="dlg-ic">${icon("sync")}</span><div class="grow"><div class="dlg-title">Patchplan – ${esc(t.title)}</div><p class="dlg-text" data-topo>…</p></div></div>
    <div class="dlg-body"><div class="form-error" hidden></div><div data-pv>${loadingPanel()}</div></div>
    <div class="dlg-foot"><span class="spacer"></span><button class="btn gray" type="button" data-cancel>Abbrechen</button><button class="btn" type="submit" data-start disabled>${icon("play")} Plan starten</button></div></form>`, "wide");
  qs("[data-cancel]", d).onclick = () => d.close();
  const box = qs("[data-pv]", d), startBtn = qs("[data-start]", d);
  const draw = () => {
    const byId = Object.fromEntries(pv.nodes.filter((n) => n.host_id).map((n) => [n.host_id, n]));
    const rows = order.map((hid, i) => {
      const n = byId[hid], run = (n.guests || []).filter((g) => g.status === "running");
      return `<tr><td class="cb-col"><label class="sv-cb"><input type="checkbox" data-pick="${esc(hid)}" ${pick.has(hid) ? "checked" : ""} ${n.problem ? "disabled" : ""} aria-label="${esc(n.name)}"></label></td>
        <td data-l="Reihenfolge" class="nowrap"><button class="ib" type="button" data-up="${i}" ${i ? "" : "disabled"} aria-label="nach oben">▲</button><button class="ib" type="button" data-down="${i}" ${i < order.length - 1 ? "" : "disabled"} aria-label="nach unten">▼</button></td>
        <td data-l="Knoten"><b>${esc(n.name)}</b>${n.node !== n.name ? ` <span class="muted small">(${esc(n.node)})</span>` : ""}<div class="t-sub">PVE ${esc(n.version || "?")}${n.problem ? ` · <span class="plog-error">${esc(n.problem)}</span>` : ""}</div></td>
        <td data-l="Updates">${int(n.updates)}${int(n.security) ? ` <span class="muted small">(${int(n.security)} Sich.)</span>` : ""}${n.reboot ? `<div class="t-sub">Neustart nötig</div>` : ""}</td>
        <td data-l="Gäste">${run.length ? plural(run.length, "läuft", "laufen") : '<span class="muted">keine laufen</span>'}
          ${mode === "migrate" && (n.moves || []).length ? `<div class="pr-moves">${n.moves.map((m) => `<span>${gLabel(m)} → ${esc(m.to)}</span>`).join("")}</div>` : ""}</td></tr>`;
    }).join("");
    const others = pv.nodes.filter((n) => !n.host_id);
    box.innerHTML = `<div class="flex" style="flex-wrap:wrap;gap:12px;margin-bottom:12px"><div class="seg" role="group" aria-label="Modus">
        <button type="button" data-mode="migrate" aria-pressed="${mode === "migrate"}">Gäste verschieben</button><button type="button" data-mode="inplace" aria-pressed="${mode === "inplace"}">Ohne Verschieben</button></div>
        <label class="check"><input type="checkbox" data-always ${always ? "checked" : ""}><span class="ct"><span>Auch neu starten, wenn nicht nötig</span></span></label></div>
      ${pv.blockers.map((b) => callout("red", "Geht so nicht", esc(b))).join("")}${pv.warnings.map((w) => callout("yellow", "Hinweis", esc(w))).join("")}
      <div class="table-wrap"><table class="resp"><thead><tr><th class="cb-col"></th><th></th><th>Knoten (Reihenfolge)</th><th>Updates</th><th>Gäste${mode === "migrate" ? " → Ziel" : ""}</th></tr></thead><tbody>${rows}</tbody></table></div>
      ${others.length ? `<p class="small muted" style="margin:8px 0">Nicht in PK95 Patch: ${others.map((n) => esc(n.name) + (n.online ? "" : " (offline)")).join(", ")} – werden nicht aktualisiert${mode === "migrate" ? ", können aber Gäste aufnehmen" : ""}.</p>` : ""}
      <ul class="plan-notes">${pv.notes.map((n) => `<li>${esc(n)}</li>`).join("")}</ul>`;
    startBtn.disabled = pv.blockers.length > 0 || !order.some((h) => pick.has(h));
    qsa("[data-mode]", box).forEach((b) => b.onclick = () => { if (b.dataset.mode !== mode) { mode = b.dataset.mode; load(); } });
    qs("[data-always]", box).onchange = (e) => { always = e.target.checked; };
    qsa("[data-pick]", box).forEach((c) => c.onchange = () => { if (c.checked) pick.add(c.dataset.pick); else pick.delete(c.dataset.pick); draw(); });
    const swap = (i, j) => { [order[i], order[j]] = [order[j], order[i]]; draw(); };
    qsa("[data-up]", box).forEach((b) => b.onclick = () => swap(Number(b.dataset.up), Number(b.dataset.up) - 1));
    qsa("[data-down]", box).forEach((b) => b.onclick = () => swap(Number(b.dataset.down), Number(b.dataset.down) + 1));
  };
  const load = async () => {
    try { pv = await GET(`/api/pveplans/preview?key=${enc(t.key)}&mode=${mode}`); } catch (e) { box.innerHTML = callout("red", "Vorschau nicht möglich", esc(e.message)); return; }
    qs("[data-topo]", d).textContent = pv.topology;
    if (!order) {
      // nodes without running guests first: less to move, fewer moves back and forth
      order = pv.nodes.filter((n) => n.host_id).sort((a, b) => (a.guests || []).filter((g) => g.status === "running").length - (b.guests || []).filter((g) => g.status === "running").length).map((n) => n.host_id);
      pv.nodes.forEach((n) => { if (n.host_id && !n.problem) pick.add(n.host_id); });
    }
    draw();
  };
  qs("form", d).onsubmit = async (e) => {
    e.preventDefault();
    const hosts = order.filter((h) => pick.has(h));
    if (!(await confirmDialog({ title: "Patchplan starten?", text: `${hosts.length === 1 ? "1 Knoten" : hosts.length + " Knoten"} werden nacheinander aktualisiert und bei Bedarf neu gestartet${mode === "migrate" ? ", ihre Gäste vorher wegmigriert" : " – die Gäste starten dabei neu"}.`, button: "Starten", tone: "", ic: "play" }))) return;
    try {
      const p = await POST("/api/pveplans", { key: t.key, mode, always, hosts });
      d.close();
      go(`/proxmox?plan=${enc(p.id)}`);
    } catch (err) { showErrors(d, err); }
  };
  load();
}

// reportDialog: download or send the patch report of a month (the current one and the 12 before).
async function reportDialog() {
  const sites = ((await GET("/api/sites").catch(() => ({}))).sites) || [];
  const now = new Date();
  const months = [...Array(13).keys()].map((i) => {
    const d = new Date(now.getFullYear(), now.getMonth() - i, 1);
    const key = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}`;
    return [key, d.toLocaleDateString("de-DE", { month: "long", year: "numeric" }) + (i === 0 ? " (bis heute)" : "")];
  });
  formDialog({
    title: "Patch-Bericht", ic: "download",
    text: "Installationen, aktualisierte Pakete pro Client, Neustarts und offene Punkte eines Monats als PDF – etwa als Nachweis für die Geschäftsführung oder Prüfungen. Der Stand der Clients (offene Updates, Lücken) ist der von jetzt.",
    fields: [{ name: "month", label: "Monat", type: "select", value: months[now.getDate() < 8 ? 1 : 0][0], options: months, wide: sites.length < 2 },
      ...(sites.length > 1 ? [{ name: "site", label: "Standort", type: "select", value: "", options: [["", "Alle Clients"], ...sites.map((c) => [c, c])], hint: "„Jetzt verschicken“ sendet immer den Gesamtbericht." }] : [])],
    button: "PDF herunterladen",
    extraButtons: `<button class="btn gray" type="button" data-rsend>${icon("bell")} Jetzt verschicken</button>`,
    onMount: (dlg) => {
      qs("[data-rsend]", dlg).onclick = (e) => run(e.currentTarget, async () => {
        await POST("/api/report/send", { month: qs('[name="month"]', dlg).value });
      }, "Patch-Bericht verschickt.");
    },
    submit: async (v) => {
      const a = document.createElement("a");
      a.href = `/api/report.pdf?month=${enc(v.month)}${v.site ? `&site=${enc(v.site)}` : ""}`;
      document.body.appendChild(a); a.click(); a.remove();
    },
  });
}

// releaseDialog: Debian major upgrade – check first (read-only), then the upgrade with the
// failing third-party sources disabled. The server checks everything again.
function releaseDialog(h, after) {
  const d = openDialog(`<form method="dialog" novalidate><div class="dlg-head"><span class="dlg-ic red">${icon("rocket")}</span><div class="grow"><div class="dlg-title">Distributions-Upgrade – ${esc(h.name)}</div><p class="dlg-text" data-sub></p></div></div>
    <div class="dlg-body"><div class="form-error" hidden></div><div data-rb>${loadingPanel()}</div></div>
    <div class="dlg-foot"><button class="btn gray" type="button" data-recheck hidden>${icon("refresh")} Neu prüfen</button><span class="spacer"></span><button class="btn gray" type="button" data-cancel>Schließen</button><button class="btn red" type="submit" data-go-rel disabled>${icon("rocket")} Upgrade starten</button></div></form>`, "wide");
  qs("[data-cancel]", d).onclick = () => d.close();
  const box = qs("[data-rb]", d), goBtn = qs("[data-go-rel]", d), reBtn = qs("[data-recheck]", d);
  let o = null, waiting = 0;
  const draw = () => {
    qs("[data-sub]", d).textContent = `${o.from_name} → ${o.to_name}`;
    const c = o.check;
    const ubu = ["focal", "jammy", "noble"].includes(o.from);
    const win = o.from.startsWith("win");
    qs(".dlg-title", d).textContent = `${win ? "Windows-Feature-Upgrade" : "Distributions-Upgrade"} – ${h.name}`;
    const intro = win ? `<p class="small" style="margin:0 0 12px">Ablauf: Zielversion <b>${esc(o.to_name)}</b> über die Windows-Update-Richtlinie <code>TargetReleaseVersion</code> einstellen → Feature-Update von Windows Update laden und installieren (meist 30–90 Minuten) → Neustart mit Countdown für angemeldete Benutzer. Programme, Dateien und Einstellungen bleiben erhalten; Windows kann innerhalb von 10 Tagen zurück zur alten Version (Einstellungen → System → Wiederherstellung).</p>` : ubu ? `<p class="small" style="margin:0 0 12px">Ablauf: Paketquellen sichern → alle Updates für ${esc(o.from_name)} → <code>do-release-upgrade</code> (das Werkzeug von Ubuntu, nicht interaktiv) → bei Bedarf Neustart. Lokale Konfigurationsdateien bleiben erhalten; Fremdquellen (PPAs) schaltet Ubuntu dabei ab.</p>` : `<p class="small" style="margin:0 0 12px">Ablauf: Paketquellen sichern → alle Updates für ${esc(o.from_name)} → Quellen auf <b>${esc(o.to)}</b> umstellen → <code>apt upgrade --without-new-pkgs</code> → <code>apt full-upgrade</code> → bei Bedarf Neustart. Lokale Konfigurationsdateien bleiben erhalten. Bricht ab (und stellt die Quellen zurück), wenn Paketlisten fehlen oder wichtige Pakete wie openssh-server entfernt würden.</p>`;
    if (waiting) { box.innerHTML = intro + `<div class="panel flex"><span class="spinner"></span> Prüfe den Client – ändert nichts …</div>`; goBtn.disabled = true; return; }
    if (!c) { box.innerHTML = intro + `<div class="panel flex" style="justify-content:space-between;flex-wrap:wrap;gap:8px"><span>${win ? "Zuerst prüfen: Platz, Arbeitsspeicher, TPM, Secure Boot, die Einschätzung von Windows selbst und ob Windows Update die Version anbietet." : `Zuerst prüfen: Platz, Paketzustand und ob jede Paketquelle ${esc(o.to)} anbietet.`} Die Prüfung ändert nichts am ${win ? "PC" : "Client"}.</span><button class="btn" type="button" data-check>${icon("search")} Jetzt prüfen</button></div>`;
      qs("[data-check]", box).onclick = () => check(); goBtn.disabled = true; return; }
    const free = Object.entries(c.info.free || {}).map(([m, v]) => `${esc(m)}: ${(int(v) / 1024).toFixed(1).replace(".", ",")} GB`).join(" · ");
    const src = (c.info.sources || []).map((x) => `<tr><td data-l="Quelle" class="mono small">${esc(x.file)}</td><td data-l="Art" class="small">${x.official ? "Debian" : "Fremdquelle"}</td>
      <td data-l="${esc(o.to)}">${x.ok ? pill("vorhanden", "green") : pill("fehlt", x.official ? "rose" : "amber")}${x.detail ? `<div class="t-sub">${esc(x.detail)}</div>` : ""}</td>
      <td data-l="Beim Upgrade">${x.ok ? "wird umgestellt" : x.official ? "—" : `<label class="check"><input type="checkbox" data-dis="${esc(x.file)}" checked disabled><span class="ct"><span>wird deaktiviert</span></span></label>`}</td></tr>`).join("");
    box.innerHTML = intro + (o.blockers || []).map((b) => callout("red", "Geht so nicht", esc(b))).join("") + (o.warnings || []).map((w) => callout("yellow", "Hinweis", esc(w))).join("") +
      (o.disable.length ? callout("yellow", "Fremdquellen ohne " + o.to, `${esc(o.disable.join(", "))} gibt es für ${esc(o.to_name)} (noch) nicht. Sie werden deaktiviert (Datei bekommt die Endung <code>.pk95-disabled</code>) – die Pakete daraus bleiben installiert, bekommen aber keine Updates mehr, bis die Quelle von Hand wieder aktiviert ist.`) : "") +
      (win ? `<p class="small muted" style="margin:8px 0">Geprüft ${esc(fmtTime(c.at, true))}</p>
      <table class="kv"><tr><td>Freier Platz</td><td>${free || "—"}</td></tr>
        <tr><td>Arbeitsspeicher</td><td>${c.info.ram ? `${(int(c.info.ram) / 1024).toFixed(1).replace(".", ",")} GB` : "—"}</td></tr>
        <tr><td>TPM</td><td>${esc(c.info.tpm && c.info.tpm !== "none" ? c.info.tpm : "keins gefunden")}</td></tr>
        <tr><td>Secure Boot</td><td>${esc({ on: "eingeschaltet", off: "ausgeschaltet", unsupported: "nicht unterstützt (kein UEFI)" }[c.info.secureboot] || "—")}</td></tr>
        <tr><td>Windows-Einschätzung</td><td>${c.info.compat ? pill({ Green: "kompatibel", Yellow: "mit Hinweisen", Red: "nicht kompatibel" }[c.info.compat] || c.info.compat, { Green: "green", Yellow: "amber", Red: "rose" }[c.info.compat] || "") : '<span class="muted">noch keine</span>'}${c.info.reason ? `<div class="t-sub">${esc(c.info.reason)}</div>` : ""}</td></tr>
        <tr><td>Windows Update</td><td>${c.info.offer === "yes" ? pill("bietet " + o.to_name + " an", "green") : pill("noch nicht angeboten", "amber")}</td></tr></table>` :
      `<p class="small muted" style="margin:8px 0">Geprüft ${esc(fmtTime(c.at, true))} · frei ${free || "—"} · dpkg ${c.info.audit === "ok" ? "in Ordnung" : "mit Fehlern"}</p>
      <div class="table-wrap"><table class="resp"><thead><tr><th>Quelle</th><th>Art</th><th>${esc(o.to)}</th><th>Beim Upgrade</th></tr></thead><tbody>${src}</tbody></table></div>`) + `
      <div class="form-grid" style="margin-top:12px">
        ${field({ name: "backup", type: "checkbox", wide: true, label: `Ich habe eine aktuelle Sicherung bzw. einen Snapshot dieses ${win ? "PCs" : "Clients"}`, hint: win ? "Windows behält die alte Version 10 Tage zum Zurückgehen – eine Sicherung ersetzt das nicht." : "Ein Distributions-Upgrade lässt sich nicht rückgängig machen. Bei Proxmox-Gästen: vorher einen Snapshot anlegen." })}
        ${field({ name: "reboot", type: "checkbox", wide: true, value: true, label: win ? "Danach neu starten (nötig – erst der Neustart schließt das Upgrade ab; 5 Minuten Countdown)" : "Danach neu starten (empfohlen – neuer Kernel, neue C-Bibliothek)" })}
      </div>`;
    const bk = qs('[name="backup"]', box);
    goBtn.disabled = (o.blockers || []).length > 0 || !bk.checked;
    bk.onchange = () => { goBtn.disabled = (o.blockers || []).length > 0 || !bk.checked; };
  };
  const load = async () => {
    const r = await GET(`/api/hosts/${enc(h.id)}`);
    o = r.detail.release;
    if (!o) { box.innerHTML = callout("green", "Kein Upgrade nötig", "Der Client läuft bereits mit der neuesten unterstützten Version."); goBtn.disabled = true; reBtn.hidden = true; return null; }
    reBtn.hidden = !o.check;
    draw();
    return r.detail.row.job;
  };
  // check runs the read-only check and waits for it
  const check = async () => {
    try {
      const j = await POST(`/api/hosts/${enc(h.id)}/release-check`);
      waiting = j.id; draw();
      for (let i = 0; i < 200 && d.open; i++) {
        await new Promise((res) => setTimeout(res, 2000));
        let jj;
        try { jj = await GET(`/api/jobs/${enc(j.id)}`); } catch (e) { if (e.network || e.status >= 500) continue; throw e; } // the server is away for a moment
        if (jj.state !== "queued" && jj.state !== "running") {
          waiting = 0;
          if (jj.state !== "ok") showErrors(d, new Error("Prüfung fehlgeschlagen: " + (jj.summary || jj.state)));
          await load();
          return;
        }
      }
      if (d.open) throw new Error("Der Client hat die Prüfung noch nicht abgeschlossen. Sie steht unter „Aufträge“; öffne diesen Dialog danach noch einmal.");
    } catch (e) { waiting = 0; if (d.open) { draw(); showErrors(d, e); } }
  };
  reBtn.onclick = () => check();
  qs("form", d).onsubmit = async (e) => {
    e.preventDefault();
    const reboot = qs('[name="reboot"]', box).checked;
    const win = o.from.startsWith("win");
    if (!(await confirmDialog({ title: `${h.name} auf ${o.to_name} upgraden?`, text: win ? `Download und Installation dauern meist 30–90 Minuten${reboot ? ", danach startet der PC mit Countdown neu (der Neustart selbst dauert länger als sonst)" : ""}. Angemeldete Benutzer können weiterarbeiten, bis der Countdown erscheint.` : `Das dauert je nach Client 10 bis 60 Minuten${reboot ? ", danach startet er neu" : ""}. Dienste können währenddessen kurz ausfallen. Rückgängig machen lässt sich das nur über die Sicherung.`, button: "Upgrade starten", ic: "rocket" }))) return;
    try {
      await POST(`/api/hosts/${enc(h.id)}/release`, { disable: o.disable, reboot });
      d.close();
      toast(`${win ? "Feature-Upgrade" : "Distributions-Upgrade"} gestartet – der Fortschritt erscheint oben auf der Seite.`);
      if (after) after();
    } catch (err) { showErrors(d, err); }
  };
  load().catch((e) => { box.innerHTML = callout("red", "Fehler", esc(e.message)); });
}

// ---------- update blocks ----------
const fmtDay = (ts) => new Date(ts * 1000).toLocaleDateString("de-DE");
// noEpoch: "1:8.4.24-1+deb12u1" → "8.4.24-1+deb12u1" (the exact build; shortening it to 8.4.24
// blocks every build of that release – distributions ship security fixes as new builds)
const noEpoch = (v) => String(v || "").replace(/^\d+:/, "");

// blockDialog: block an update (one version or all), for one server, a policy or all servers.
async function blockDialog(pre, after) {
  let groups = [], hosts = [];
  try { [groups, hosts] = await Promise.all([GET("/api/groups"), GET("/api/hosts")]); groups = groups.groups || groups; hosts = hosts.hosts || hosts; } catch (e) { /* the preset still works */ }
  const opts = [["all", "Alle Clients"]];
  if (pre.groupId && !groups.some((x) => x.id === pre.groupId)) opts.push(["group:" + pre.groupId, `Richtlinie ${pre.groupName}`]);
  groups.forEach((x) => opts.push(["group:" + x.id, `Richtlinie ${x.name}`]));
  if (pre.scope && pre.scope.startsWith("host:") && !hosts.some((x) => "host:" + x.id === pre.scope)) opts.push([pre.scope, `Nur ${pre.hostName}`]);
  hosts.forEach((x) => opts.push(["host:" + x.id, `Nur ${x.name}`]));
  formDialog({
    title: "Update sperren", ic: "lock",
    text: "Gesperrte Updates installiert PK95 Patch nicht – weder per Richtlinie noch über „Updates installieren“ oder den Patchplan –, auch nicht als Abhängigkeit eines anderen Pakets. Freigeben geht jederzeit unter „Update-Sperren“.",
    fields: [
      { name: "pattern", label: "Paket", value: pre.pattern || "", mono: true, required: true, hint: "Name oder Muster mit *, z. B. php8.4-* für alle PHP-8.4-Pakete." },
      { name: "version", label: "Version", value: pre.version || "", mono: true, placeholder: "leer = alle Versionen", hint: "Genau dieser Build. Gekürzt auf z. B. 8.4.24 sperrt es alle Builds davon (auch spätere Sicherheitsfixes der Distribution), nicht aber 8.4.25. Leer = alle Versionen." },
      { name: "where", label: "Gilt für", type: "select", value: pre.scope || "all", options: opts },
      { name: "until", label: "Automatisch freigeben am", type: "date", value: "", hint: "Leer = bis du sie von Hand freigibst." },
      { name: "reason", label: "Grund", type: "textarea", rows: 2, wide: true, value: "", placeholder: "z. B. Regression in 8.4.24, warten auf 8.4.25" },
    ],
    button: "Sperren",
    submit: async (v) => {
      const [scope, target] = v.where === "all" ? ["all", ""] : v.where.split(":");
      const until = v.until ? Math.floor(new Date(v.until + "T00:00:00").getTime() / 1000) : 0;
      await POST("/api/blocks", { pattern: v.pattern.trim(), version: v.version.trim(), scope, target, reason: v.reason, until });
      toast("Update gesperrt.");
      if (after) after();
    },
  });
}

async function releaseBlock(id, after) {
  if (!(await confirmDialog({ title: "Sperre aufheben?", text: "Das Update kann danach wieder installiert werden – im nächsten Wartungsfenster der Richtlinie oder von Hand.", button: "Freigeben", tone: "", ic: "lock" }))) return;
  try { await DEL(`/api/blocks/${enc(id)}`); toast("Sperre aufgehoben."); if (after) after(); } catch (e) { toastErr(e); }
}

PAGES["/blocks"] = async (el, token) => {
  el.innerHTML = pageHead("Update-Sperren", "Gesperrte Updates installiert PK95 Patch nicht – bis du sie freigibst oder das Datum erreicht ist. Sperren lassen sich auch direkt in der Update-Liste eines Clients setzen (Schloss-Symbol).",
    `<button class="btn" type="button" data-new>${icon("plus")} Sperre anlegen</button>`) + `<div data-list>${loadingPanel()}</div>`;
  const load = async () => {
    const r = await GET("/api/blocks");
    if (token !== pageToken) return;
    const list = r.blocks || [];
    qs("[data-list]", el).innerHTML = !list.length ? `<div class="panel">${empty("Keine Sperren", "Alle Updates dürfen installiert werden.", "", "lock")}</div>` :
      `<div class="panel flush"><div class="table-wrap"><table class="resp"><thead><tr><th>Paket</th><th>Version</th><th>Gilt für</th><th>Hält zurück</th><th>Gesperrt</th><th></th></tr></thead><tbody>
      ${list.map((b) => `<tr><td data-l="Paket" class="mono small"><b>${esc(b.pattern)}</b>${b.reason ? `<div class="t-sub" style="font-family:var(--font)">${esc(b.reason)}</div>` : ""}</td>
        <td data-l="Version" class="mono small">${b.version ? esc(b.version) : '<span class="muted">alle</span>'}</td>
        <td data-l="Gilt für" class="small">${esc(b.scope_name)}</td>
        <td data-l="Hält zurück" class="small">${b.holds.length ? esc(b.holds.slice(0, 4).join(", ")) + (b.holds.length > 4 ? ` <span class="muted">+${b.holds.length - 4}</span>` : "") : '<span class="muted">derzeit nichts</span>'}</td>
        <td data-l="Gesperrt" class="small nowrap">${esc(fmtTime(b.created, true))}<div class="t-sub">${esc(b.by)}${b.until ? ` · bis ${esc(fmtDay(b.until))}` : ""}</div></td>
        <td><button class="btn gray sm" type="button" data-rel="${esc(b.id)}">Freigeben</button></td></tr>`).join("")}</tbody></table></div></div>`;
    qsa("[data-rel]", el).forEach((b) => b.onclick = () => releaseBlock(b.dataset.rel, load));
  };
  qs("[data-new]", el).onclick = () => blockDialog({}, load);
  const loadF = async () => {
    const r = await GET("/api/freezes");
    if (token !== pageToken) return;
    const list = r.freezes || [];
    const st = { active: pill("läuft", "amber", true), coming: pill("geplant", "blue"), ended: pill("vorbei", "") };
    qs("[data-flist]", el).innerHTML = !list.length ? `<div class="panel">${empty("Keine Sperrzeiten", "Die Richtlinien installieren in jedem Wartungsfenster.", "", "calendar")}</div>` :
      `<div class="panel flush"><div class="table-wrap"><table class="resp"><thead><tr><th>Zeitraum</th><th>Gilt für</th><th>Grund</th><th>Eingetragen</th><th></th></tr></thead><tbody>
      ${list.map((f) => `<tr><td data-l="Zeitraum" class="nowrap">${st[f.state] || ""} <b>${esc(fmtDate(f.from))} – ${esc(fmtDate(f.to))}</b></td><td data-l="Gilt für" class="small">${esc(f.scope_name)}</td>
        <td data-l="Grund" class="small">${esc(f.reason || "—")}</td><td data-l="Eingetragen" class="small nowrap">${esc(fmtTime(f.created, true))}<div class="t-sub">${esc(f.by)}</div></td>
        <td><button class="btn gray sm" type="button" data-fdel="${esc(f.id)}">${f.state === "ended" ? "Entfernen" : "Aufheben"}</button></td></tr>`).join("")}</tbody></table></div></div>`;
    qsa("[data-fdel]", el).forEach((b) => b.onclick = async () => {
      if (!(await confirmDialog({ title: "Sperrzeit aufheben?", text: "Die Richtlinien installieren dann wieder in ihren Wartungsfenstern.", button: "Aufheben", tone: "", ic: "calendar" }))) return;
      try { await DEL(`/api/freezes/${enc(b.dataset.fdel)}`); toast("Sperrzeit aufgehoben."); loadF(); } catch (e) { toastErr(e); }
    });
  };
  el.insertAdjacentHTML("beforeend", `<div class="panel-head" style="margin-top:24px;padding:0"><div><div class="section-title" style="margin:0">Sperrzeiten</div><p class="small muted" style="margin:4px 0 0">Tage ohne automatische Updates und Neustarts (z. B. Feiertage, Projekte). Prüfungen laufen weiter, von Hand installieren geht.</p></div>
    <button class="btn gray" type="button" data-fnew>${icon("plus")} Sperrzeit eintragen</button></div><div data-flist style="margin-top:12px">${loadingPanel()}</div>`);
  qs("[data-fnew]", el).onclick = () => freezeDialog(loadF);
  await Promise.all([load(), loadF()]);
  every(60000, token, () => Promise.all([load(), loadF()]));
};

async function freezeDialog(after) {
  let groups = [];
  try { const r = await GET("/api/groups"); groups = r.groups || r; } catch (e) { /* all servers still works */ }
  const today = new Date().toLocaleDateString("sv-SE"); // YYYY-MM-DD of the local day (toISOString is UTC)
  formDialog({
    title: "Sperrzeit eintragen", ic: "calendar",
    text: "In diesem Zeitraum installieren die Richtlinien nichts und starten nichts neu. Die Clients werden weiter geprüft; Meldungen zu neuen Sicherheitsupdates kommen wie gewohnt.",
    fields: [
      { name: "from", label: "Von", type: "date", value: today, required: true },
      { name: "to", label: "Bis einschließlich", type: "date", value: "", required: true },
      { name: "where", label: "Gilt für", type: "select", value: "all", options: [["all", "Alle Richtlinien"], ...groups.map((g) => ["group:" + g.id, `Richtlinie ${g.name}`])] },
      { name: "reason", label: "Grund", wide: true, value: "", placeholder: "z. B. Weihnachten, Jahresabschluss" },
    ],
    button: "Eintragen",
    submit: async (v) => {
      const [scope, target] = v.where === "all" ? ["all", ""] : v.where.split(":");
      await POST("/api/freezes", { from: v.from, to: v.to, scope, target, reason: v.reason });
      toast("Sperrzeit eingetragen.");
      if (after) after();
    },
  });
}

// Maintenance calendar: the windows of the next days per policy and what they would do.
PAGES["/calendar"] = async (el, token) => {
  let days = 14;
  el.innerHTML = pageHead("Wartungskalender", "Wann welche Update-Richtlinie auf welchen Clients installiert – Pakete und, mit eigenem Fenster, Docker-Container und Web-Anwendungen. Die Zahl der Updates gilt für das jeweils nächste Fenster (Stand der letzten Prüfung); Sperrzeiten sind durchgestrichen.") +
    `<div class="rp-bar"><div class="seg" role="group" aria-label="Zeitraum"><button type="button" data-d="7" aria-pressed="false">7 Tage</button><button type="button" data-d="14" aria-pressed="true">14 Tage</button><button type="button" data-d="31" aria-pressed="false">31 Tage</button></div></div><div data-list>${loadingPanel()}</div>`;
  const hm = (ts) => { const d = new Date(ts * 1000); return `${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`; };
  const hostChip = (h, kind) => {
    let t = h.done ? "erledigt" : h.updates < 0 ? "" : h.updates ? plural(h.updates, "Update", "Updates") : "nichts";
    if ((kind === "docker" || kind === "apps") && !h.done && !h.docker && !h.apps) t = "";
    if (h.waiting) t += `${t ? ", " : ""}${h.waiting} wartet auf Ring`;
    if (h.docker && !h.done) t += `${t ? ", " : ""}${plural(h.docker, "Container", "Container")}`;
    if (h.apps && !h.done) t += `${t ? ", " : ""}${plural(h.apps, "Anwendung", "Anwendungen")}`;
    const cls = h.done ? "done" : h.offline ? "off" : h.updates > 0 || h.docker > 0 || h.apps > 0 ? "upd" : "";
    return `<a class="cal-host ${cls}" href="/hosts/${enc(h.id)}" data-go title="${esc(h.offline ? "Agent ohne Verbindung" : "")}">${esc(h.name)}${t ? ` <small>${esc(t)}</small>` : ""}${h.reboot ? ` <span class="tag" title="Neustart ausstehend">${icon("power", "sm")}</span>` : ""}</a>`;
  };
  const load = async () => {
    const r = await GET(`/api/calendar?days=${days}`);
    if (token !== pageToken) return;
    const list = r.days || [];
    const any = list.some((d) => d.entries.length);
    qs("[data-list]", el).innerHTML = !any ? `<div class="panel">${empty("Keine Wartungsfenster", "Keine Richtlinie mit Clients installiert in diesem Zeitraum automatisch. Richtlinien legst du unter „Update-Richtlinien“ an.", "", "calendar")}</div>` :
      list.filter((d) => d.entries.length || d.frozen.length).map((d) => {
        const dt = new Date(d.day + "T12:00:00");
        return `<div class="panel cal-day"><div class="panel-head"><div class="panel-title">${DAYS[dt.getDay()]} ${dt.toLocaleDateString("de-DE")}${fmtNext(dt.getTime() / 1000).startsWith("heute") ? " · heute" : fmtNext(dt.getTime() / 1000).startsWith("morgen") ? " · morgen" : ""}</div>${d.frozen.map((f) => pill("Sperrzeit", "amber")).slice(0, 1).join("")}</div>
          ${d.frozen.length ? `<p class="panel-intro cal-freeze">${icon("lock", "sm")} ${d.frozen.map(esc).join(" · ")}</p>` : ""}
          ${d.entries.map((e) => `<div class="cal-entry${e.frozen ? " frozen" : ""}">
            <div class="cal-time">${hm(e.start)}–${hm(e.end)}</div>
            <div class="cal-body"><div class="cal-title"><a href="/policies" data-go><b>${esc(e.group)}</b></a> ${e.kind === "docker" ? `<span class="tag">${icon("apps", "sm")} Docker-Container</span>` : e.kind === "apps" ? `<span class="tag">${icon("globe", "sm")} Web-Anwendungen</span>` : modePill(e.mode)} ${e.reboot ? `<span class="tag">${icon("power", "sm")} Neustart erlaubt</span>` : ""} ${e.ring ? `<span class="tag">Ring nach ${esc(e.ring)}</span>` : ""}</div>
              ${e.frozen ? `<div class="cal-note">Gesperrt: ${esc(e.frozen)} – in diesem Fenster passiert nichts.</div>` : ""}
              <div class="cal-hosts">${e.hosts.map((h) => hostChip(h, e.kind)).join("")}</div></div></div>`).join("") || `<div class="cal-entry"><div class="cal-body cal-note">Keine Fenster an diesem Tag.</div></div>`}
        </div>`;
      }).join("");
  };
  qsa("[data-d]", el).forEach((b) => b.onclick = () => { days = +b.dataset.d; qsa("[data-d]", el).forEach((x) => x.setAttribute("aria-pressed", String(x === b))); load(); });
  await load();
  every(60000, token, load);
};

PAGES["/containers"] = async (el, token) => {
  let all = false;
  const pick = new Set();
  let shown = [];
  el.innerHTML = pageHead("Container", "Docker-Container und Web-Anwendungen aller Clients und ob es Neues gibt. Compose-Dienste lassen sich hier aktualisieren (pull und neu erstellen).",
    `<button class="btn" type="button" data-upd disabled>${icon("download")} Auswahl aktualisieren</button>`) +
    `<div class="rp-bar"><div class="seg" role="group" aria-label="Filter"><button type="button" data-f="upd" aria-pressed="true">Mit neuem Image</button><button type="button" data-f="all" aria-pressed="false">Alle</button></div></div><div data-list>${loadingPanel()}</div>`;
  const btn = qs("[data-upd]", el);
  const sync = () => { btn.disabled = !pick.size; btn.innerHTML = `${icon("download")} Auswahl aktualisieren${pick.size ? ` (${pick.size})` : ""}`; };
  const load = async () => {
    const r = await GET("/api/containers");
    if (token !== pageToken) return;
    const list = (r.containers || []).filter((v) => all || v.update === "update");
    const apps = (r.apps || []).filter((a) => all || a.update);
    shown = list;
    prunePick(pick, list.map(ctKey)); // only what is listed can be updated
    sync();
    qs("[data-list]", el).innerHTML = (apps.length ? `<div class="panel flush"><div class="panel-head" style="padding-top:12px"><div class="panel-title">Web-Anwendungen <span class="muted small">${all ? plural(apps.length, "Installation", "Installationen") : plural(apps.length, "mit Update", "mit Update")}</span></div></div>
      <p class="panel-intro" style="padding:0 16px 8px">WordPress, Nextcloud und Nextcloud AIO – aktualisiert wird auf der Seite des Clients unter „Anwendungen“.</p>${appTable(apps, true, true)}</div>` : "") + (!list.length ? `<div class="panel">${empty(all ? "Keine Container" : "Alle Images aktuell", all ? "Auf keinem Client meldet Docker Container." : "Kein Container hat ein neueres Image – oder es ist nicht prüfbar (privat, lokal gebaut). „Alle“ zeigt jeden Container.", "", "apps")}</div>` :
      `<div class="panel flush">${containerTable(list, pick, true)}</div>`);
    qsa("[data-ct]", el).forEach((c) => c.onchange = () => { if (c.checked) pick.add(c.dataset.ct); else pick.delete(c.dataset.ct); sync(); });
  };
  qsa("[data-f]", el).forEach((b) => b.onclick = () => { all = b.dataset.f === "all"; qsa("[data-f]", el).forEach((x) => x.setAttribute("aria-pressed", String(x === b))); load(); });
  btn.onclick = () => updateContainers(shown.filter((v) => v.target && pick.has(ctKey(v))), (ok) => { ok.forEach((v) => pick.delete(ctKey(v))); sync(); load(); });
  await load();
  every(30000, token, load);
};

// unholdDialog: release package locks (apt-mark unhold / dnf versionlock delete), then scan.
function unholdDialog(h, inv, after) {
  const held = inv.held || [], kept = inv.kept_back || [];
  formDialog({
    title: `Sperre aufheben – ${h.name}`, ic: "lock",
    text: "Gesperrte Pakete (<code>apt-mark hold</code>) aktualisiert weder apt noch PK95 Patch. Oft wurde die Sperre absichtlich gesetzt, weil eine neue Version Probleme macht – dann besser lassen. Nach dem Aufheben prüft PK95 Patch den Client neu; installiert wird erst, wenn du es auslöst oder die Richtlinie es tut.",
    fields: held.map((n, i) => ({ name: "p_" + i, type: "checkbox", wide: true, label: n, value: kept.includes(n) || held.length === 1, hint: kept.includes(n) ? "Hält ein Update zurück" : "" })),
    button: "Sperre aufheben",
    submit: async (v) => {
      const packages = held.filter((n, i) => v["p_" + i]);
      if (!packages.length) throw new Error("Bitte mindestens ein Paket wählen.");
      await POST(`/api/hosts/${enc(h.id)}/hold`, { action: "unhold", packages });
      toast("Sperre wird aufgehoben – danach wird neu geprüft.");
      if (after) after();
    },
  });
}

// restartDialog: restart the services that still run replaced code (protected ones are not offered).
function restartDialog(h, inv, after) {
  const free = (inv.restart || []).filter((x) => !x.protected).map((x) => x.unit);
  formDialog({
    title: `Dienste neu starten – ${h.name}`, ic: "refresh",
    text: "Die ausgewählten Dienste werden nacheinander mit <code>systemctl restart</code> neu gestartet. Verbindungen zu ihnen brechen kurz ab (z. B. laufende Datenbankabfragen).",
    fields: free.map((u, i) => ({ name: "u_" + i, type: "checkbox", wide: true, label: u, value: true })),
    button: "Neu starten",
    submit: async (v) => {
      const units = free.filter((u, i) => v["u_" + i]);
      if (!units.length) throw new Error("Bitte mindestens einen Dienst wählen.");
      await POST(`/api/hosts/${enc(h.id)}/restart`, { units });
      toast(`${plural(units.length, "Dienst", "Dienste")} – Neustart beauftragt.`);
      if (after) after();
    },
  });
}

// fullUpgradeDialog: apt full-upgrade incl. the held-back packages; the removals of the preview
// are the only ones allowed (the host refuses if apt wants to remove anything else).
function fullUpgradeDialog(h, inv, g, after) {
  const fp = inv.full_plan || { install: [], remove: [] };
  const kept = new Set(inv.kept_back || []);
  const globRe = (pat) => new RegExp("^" + pat.replace(/[.+^${}()|[\]\\]/g, "\\$&").replace(/\*/g, ".*").replace(/\?/g, ".") + "$");
  const exRes = (g.exclude || []).map(globRe);
  const excluded = (n) => exRes.some((re) => re.test(n));
  const list = (names, cls) => `<div class="pkg-chips">${names.map((n) => excluded(n) && !cls ? `<code class="ex" title="Ausgeschlossen – bleibt gesperrt">${esc(n)}</code>` : `<code class="${kept.has(n) ? "kept" : cls || ""}">${esc(n)}</code>`).join(" ")}</div>`;
  const ex = (g.exclude || []).length ? ` Ausschlüsse der Richtlinie (${esc(g.exclude.join(", "))}) bleiben gesperrt.` : "";
  formDialog({
    title: `Full-Upgrade – ${h.name}`, ic: "download",
    text: `Installiert alle Updates einschließlich der zurückgehaltenen (<code>apt full-upgrade</code>, Stand letzte Prüfung).${ex}`,
    extra: `<div class="full-plan"><p class="small" style="margin:14px 0 4px"><b>${plural(fp.install.length, "Paket", "Pakete")} installieren oder aktualisieren</b> (hervorgehoben: bisher zurückgehalten${fp.install.some(excluded) ? ", durchgestrichen: ausgeschlossen" : ""})</p>${list(fp.install)}` +
      (fp.remove.length ? `<p class="small" style="margin:12px 0 4px"><b class="rm-text">${plural(fp.remove.length, "Paket", "Pakete")} entfernen</b></p>${list(fp.remove, "rm")}
      <p class="small muted" style="margin-top:8px">Nur diese Pakete dürfen entfernt werden – will apt mehr entfernen (Paketquellen haben sich geändert), bricht der Auftrag ab.</p>` : `<p class="small muted" style="margin-top:12px">Es wird nichts entfernt – bricht ab, falls sich das bis zur Installation ändert.</p>`) + "</div>",
    fields: [{ name: "restart", type: "checkbox", wide: true, label: "Danach betroffene Dienste neu starten", value: true },
      { name: "reboot", type: "checkbox", wide: true, label: "Danach neu starten, wenn erforderlich" }],
    button: fp.remove.length ? "Installieren und entfernen" : "Installieren",
    submit: async (v) => {
      await POST(`/api/hosts/${enc(h.id)}/upgrade`, { mode: "full", remove: fp.remove, reboot: v.reboot, restart: v.restart });
      toast("Full-Upgrade beauftragt.");
      if (after) after();
    },
  });
}

// ---------- add / edit host ----------
function hostDialog(h, groups, publicKey, done) {
  const isNew = !h;
  h = h || { transport: "ssh", port: 22, user: "root", group_id: "default" };
  const ssh = h.transport === "ssh";
  const gopts = (groups || []).map((g) => [g.id, `${g.name} – ${(MODES[g.mode] || MODES.off)[0]}`]);
  const fields = [
    { name: "name", label: "Name", value: h.name || "", placeholder: ssh ? "z. B. web01" : "", hint: isNew ? "Leer = Hostname." : "" },
    { name: "group_id", label: "Update-Richtlinie", type: "select", value: h.group_id, options: gopts },
    { name: "site", label: "Standort", value: h.site || "", list: "dl-site", placeholder: "z. B. Rechenzentrum, Büro Köln", hint: "Optional – gruppiert Clients und ergibt einen Bericht je Standort." },
  ];
  if (ssh) fields.push(
    { name: "address", label: "Hostname oder IP-Adresse", value: h.address || "", required: true, mono: true },
    { name: "port", label: "SSH-Port", type: "number", value: h.port || 22, min: 1, max: 65535 },
    { name: "user", label: "Benutzer", value: h.user || "root", mono: true },
    { name: "sudo", type: "checkbox", label: "sudo ohne Passwort verwenden", value: !!h.sudo, hint: "Nur nötig, wenn der Benutzer nicht root ist (NOPASSWD in /etc/sudoers.d)." },
  );
  fields.push({ name: "notes", label: "Notizen", type: "textarea", value: h.notes || "", wide: true });
  if (!isNew) fields.push({ name: "disabled", type: "checkbox", label: "Deaktiviert", value: !!h.disabled, hint: "Keine Prüfungen und keine automatischen Updates." });
  const keyCmd = publicKey ? `mkdir -p ~/.ssh && chmod 700 ~/.ssh && echo '${publicKey}' >> ~/.ssh/authorized_keys && chmod 600 ~/.ssh/authorized_keys` : "";
  const extra = `<datalist id="dl-site"></datalist>` + (ssh ? `<div class="ssh-help"><p class="small muted" style="margin:16px 0 6px">Öffentlichen Schlüssel von PK95 Patch auf dem Client hinterlegen (als der Benutzer oben):</p>${keyCmd ? codeBlock(keyCmd) : `<p class="small">In der Demo nicht sichtbar.</p>`}
    <div class="ssh-test" data-test hidden></div></div>` : "");
  const d = formDialog({
    title: isNew ? "Client per SSH hinzufügen" : `${h.name} bearbeiten`, ic: isNew ? "plus" : "pencil",
    text: isNew ? "PK95 Patch meldet sich mit seinem eigenen Schlüssel an und führt die Prüfungen und Updates als root aus. Den Host-Schlüssel des Clients merkt es sich beim ersten Kontakt. Clients hinter einer Firewall meldest du besser mit dem <a href=\"/agents\" data-go>Agent</a> an." : "",
    fields, extra, button: isNew ? "Hinzufügen" : "Speichern",
    extraButtons: ssh ? `<button class="btn gray" type="button" data-try>${icon("terminal")} Verbindung testen</button>` :
      !isNew && h.transport === "agent" ? `<button class="btn gray" type="button" data-agentreset>${icon("key")} Agent-Zugang zurücksetzen</button>` : "",
    submit: async (v) => {
      const body = { ...h, ...v, port: Number(v.port) || 22, transport: h.transport };
      const r = isNew ? await POST("/api/hosts", body) : await PUT(`/api/hosts/${enc(h.id)}`, body);
      toast(isNew ? "Client hinzugefügt – die erste Prüfung läuft." : "Gespeichert.");
      if (done) done(r);
    },
    onMount: (dlg) => {
      bindCopy(dlg);
      GET("/api/sites").then((r) => { qs("#dl-site", dlg).innerHTML = (r.sites || []).map((c) => `<option value="${esc(c)}">`).join(""); }).catch(() => {});
      qsa("a[data-go]", dlg).forEach((a) => a.addEventListener("click", () => dlg.close()));
      const ar = qs("[data-agentreset]", dlg);
      if (ar) ar.onclick = async () => {
        if (await confirmDialog({ title: "Agent-Zugang zurücksetzen?", text: "Der bisherige Agent dieses Clients verliert den Zugang. Danach den Installationsbefehl von der Seite „Agents & SSH“ auf dem Client ausführen – Verlauf und Einstellungen bleiben erhalten.", button: "Zurücksetzen", ic: "key" }))
          run(ar, async () => { await POST(`/api/hosts/${enc(h.id)}/agent/reset`); dlg.close(); }, "Agent-Zugang zurückgesetzt.");
      };
      const t = qs("[data-try]", dlg);
      if (t) t.onclick = () => run(t, async () => {
        const v = formValues(qs("form", dlg));
        const r = await POST("/api/test/ssh", { id: h.id || "", address: v.address, port: Number(v.port) || 22, user: v.user, sudo: v.sudo });
        const box = qs("[data-test]", dlg);
        box.hidden = false;
        box.innerHTML = r.ok ? callout("green", "Verbindung in Ordnung", `${esc(r.system || "")}${r.fingerprint ? `<br><span class="small">Host-Schlüssel ${esc(r.fingerprint)}</span>` : ""}`)
          : callout("red", "Verbindung fehlgeschlagen", esc(r.error || "Unbekannter Fehler"));
      });
    },
  });
  return d;
}

// ---------- overview ----------

// The dashboard follows PK95 Monitoring: two groups of badges (are the clients reachable, are they up
// to date), a row of small fields, then everything that is open in one table. The badges "Fehler",
// "Updates" and "Sicherheit" filter that table.
const DASH_ROWS = 10; // installations and events shown before "Alle …"
// updClass: what a client has to install ("" = not checked yet). Containers and web applications count too.
const updClass = (h) => h.security ? "security" : h.updates || h.docker_updates || h.app_updates ? "updates" : h.scanned ? "ok" : "";
// last_error: the last check failed, whatever the state says – open security updates outrank it there
const isDown = (h) => h.state === "error" || h.state === "offline" || !!h.last_error;
const unassessed = (h) => !h.disabled && !!h.scanned && (!h.assessed || !!h.incomplete); // its vulnerabilities are not (all) known
// the parts of the table; a client stands in the first one that fits
const OPEN_PARTS = [
  ["Fehler", "error", isDown],
  ["Sicherheitsupdates", "warning", (h) => h.security > 0],
  ["Ohne Support oder mit kritischen Lücken", "error", (h) => h.eol === "eol" || int(h.vulns.critical) > 0],
  ["Neustart erforderlich", "warning", (h) => h.reboot],
  ["Updates", "blue", (h) => updClass(h) === "updates"],
];
// openReasons lists what is open on a client, the most important first.
function openReasons(h) {
  const r = [], crit = int(h.vulns.critical);
  if (h.state === "offline") r.push(`Kein Kontakt ${fmtSince(h.last_seen)}`);
  else if (isDown(h)) r.push("Prüfung fehlgeschlagen");
  if (h.security) r.push(plural(h.security, "Sicherheitsupdate", "Sicherheitsupdates"));
  if ((h.eol_items || []).length) r.push(`ohne Support: ${h.eol_items.join(", ")}`);
  if (crit) r.push(plural(crit, "kritische Lücke", "kritische Lücken"));
  if (h.rebooting) r.push("Neustart läuft");
  else if (h.reboot) r.push("Neustart erforderlich");
  if (h.updates > h.security) r.push(h.security ? plural(h.updates - h.security, "weiteres Update", "weitere Updates") : plural(h.updates, "Update", "Updates"));
  if (h.docker_updates) r.push(`${h.docker_updates} Container mit neuem Image`);
  if (h.app_updates) r.push(`${plural(h.app_updates, "Anwendung", "Anwendungen")} mit Update`);
  if (!h.reboot && h.restart) r.push(`${plural(h.restart, "Dienst", "Dienste")} neu starten`);
  if ((h.soon_items || []).length) r.push(`Support endet bald: ${h.soon_items.join(", ")}`);
  return r.map((x) => (x[0].toUpperCase() + x.slice(1)).replace(/^(\d+) /, "$1\u00a0"));
}
function openPill(h) {
  if (isDown(h)) return pill(h.state === "offline" ? "Offline" : "Fehler", "rose");
  if (h.security) return pill("Sicherheit", "amber");
  if (h.eol === "eol") return pill("Ohne Support", "rose");
  if (int(h.vulns.critical)) return pill("Lücken", "rose");
  return h.reboot ? pill("Neustart", "amber") : pill("Updates", "blue");
}
// dashTable: all tables of the dashboard share their column widths, so they line up below each other.
const dashHead = (cols) => `<thead><tr>${cols.map((c) => `<th>${c}</th>`).join("")}<th><span class="sr-only">Aktion</span></th></tr></thead>`;
const dashTable = (cols, rows) => `<table class="dash-tab pt-tab">${dashHead(cols)}<tbody>${rows.join("")}</tbody></table>`;
const dashClient = (id, name, os = "") => `<td class="ds-dev"><div class="ds-cl">${id ? `<a href="/hosts/${enc(id)}" data-go class="dash-dev">${icon("server", "sm")}<b>${esc(name)}</b></a>` : `<b>${esc(name)}</b>`}${os ? `<span class="ds-os" title="${esc(os)}">${esc(osShort({ os }))}</span>` : ""}</div></td>`;
const dashText = (s) => `<div class="ds-clamp" title="${esc(s)}">${esc(s)}</div>`;

// outlookRow: vulnerabilities, restarts, end of support and the next installation. Gray = nothing to do.
function outlookRow(o, hosts) {
  const t = o.totals || {}, v = t.vulns || {}, up = o.upcoming || [];
  const tile = (href, ic, label, tone, value, sub) => `<a class="otile ${tone}" href="${href}" data-go><span class="ot-ic">${icon(ic)}</span>
    <span class="ot-tx"><span class="ot-l">${label}</span><span class="ot-v">${esc(value)}</span><span class="ot-s" title="${esc(sub)}">${esc(sub)}</span></span></a>`;
  const names = (l) => l.map((h) => h.name).join(", "), on = hosts.filter((h) => !h.disabled);
  const crit = int(v.critical), high = int(v.high), noFix = int(v.open_critical) + int(v.open_high), un = on.filter(unassessed).length;
  const boot = on.filter((h) => h.reboot), eol = on.filter((h) => h.eol === "eol"), soon = on.filter((h) => h.eol === "soon");
  const next = up.filter((u) => u.start === up[0].start), pk = next.reduce((n, u) => n + int(u.packages), 0);
  return `<nav class="outlook four" aria-label="Sicherheitslücken, Neustarts, Support-Ende und nächste Installation">
    ${tile("/vulns", "warn", "Sicherheitslücken", crit ? "crit" : high ? "warn" : "", crit + high ? `${crit + high} behebbar` : un && un === on.filter((h) => h.scanned).length ? "Nicht abgeglichen" : "Keine behebbaren",
      crit + high || un ? [crit ? `${crit} kritisch` : "", high ? `${high} hoch` : "", un ? `${plural(un, "Client", "Clients")} nicht abgeglichen` : ""].filter(Boolean).join(", ") : noFix ? `${noFix} kritische oder hohe ohne Fix` : "weder kritisch noch hoch")}
    ${tile("/hosts?filter=reboot", "power", "Neustart", boot.length ? "warn" : "", boot.length ? `${plural(boot.length, "Client", "Clients")} offen` : "Keiner nötig", boot.length ? names(boot) : "kein Client wartet darauf")}
    ${tile("/hosts?filter=eol", "clock", "Support-Ende", eol.length ? "crit" : soon.length ? "warn" : "", eol.length ? `${plural(eol.length, "Client", "Clients")} ohne Support` : soon.length ? `Endet bald auf ${plural(soon.length, "Client", "Clients")}` : "Alles unterstützt",
      eol.length || soon.length ? names(eol.length ? eol : soon) : "in den nächsten 180 Tagen")}
    ${tile("/calendar", "calendar", "Nächste Installation", "", up.length ? fmtNext(up[0].start) : "Nichts geplant",
      up.length ? `${plural(pk, "Paket", "Pakete")} auf ${plural(next.length, "Client", "Clients")}` : int(t.auto) ? "nichts fällig" : "alle auf „Nur melden“")}</nav>`;
}

PAGES["/"] = async (el, token) => {
  let only = "", evFilter = lsGet("pk95patch-dash-ev") === "warn" ? "warn" : "all"; // only: "down", "updates", "security"
  const draw = async (fresh) => {
    const o = fresh || !state.ov || Date.now() - state.ovAt > 5000 ? await loadOverview() : state.ov;
    if (token !== pageToken) return;
    const hosts = o.hosts || [], t = o.totals || {};
    const actions = `<button class="btn gray" type="button" data-scanall>${icon("refresh")} Alle prüfen</button><button class="btn" type="button" data-add>${icon("plus")} Client hinzufügen</button>`;
    if (!hosts.length) {
      el.innerHTML = `<div class="dash">${pageHead("Übersicht", "Noch keine Clients.", actions)}
        ${empty("Noch keine Clients", "Melde deine Clients (Linux und Windows) mit dem Agent an oder trage sie mit SSH-Zugang ein. Unterstützt werden Debian, Ubuntu, Proxmox VE und RHEL-artige Systeme wie Rocky, AlmaLinux und Fedora.",
          `<div class="flex" style="justify-content:center;margin-top:8px"><a class="btn" href="/agents" data-go>${icon("download")} Agent installieren</a><button class="btn gray" type="button" data-add2>${icon("plus")} Per SSH hinzufügen</button></div>`, "server")}
        <div class="panel"><div class="panel-head"><div class="panel-title">So geht’s los</div></div><ol class="steps">
          <li><span><b>Clients anmelden</b> – unter <a href="/agents" data-go>Agents & SSH</a> den Befehl kopieren und auf dem Client als root ausführen. Alternativ per SSH mit dem Schlüssel von PK95 Patch.</span></li>
          <li><span><b>Prüfen</b> – PK95 Patch liest installierte Pakete und verfügbare Updates, erkennt PHP, MySQL, Nginx, Apache & Co. und gleicht sie mit bekannten Sicherheitslücken und Support-Enden ab.</span></li>
          <li><span><b>Automatisch installieren</b> – unter <a href="/policies" data-go>Update-Richtlinien</a> festlegen, wann welche Clients Sicherheits- oder alle Updates bekommen und ob sie danach neu starten dürfen.</span></li></ol></div></div>`;
      qsa("[data-add], [data-add2]", el).forEach((b) => b.onclick = addHost);
      qs("[data-scanall]", el).onclick = (e) => run(e.currentTarget, () => draw(true));
      return;
    }
    const on = hosts.filter((h) => !h.disabled), down = on.filter(isDown), fresh0 = on.filter((h) => h.state === "new");
    const cls = (k) => on.filter((h) => updClass(h) === k), upd = cls("updates"), sec = cls("security"), okN = cls("ok").length;
    const match = { down: isDown, updates: (h) => updClass(h) === "updates", security: (h) => updClass(h) === "security" };
    if (only && !on.some(match[only])) only = "";
    // key "" = a link to the clients, otherwise the filter; gray = nothing there
    const badge = (key, tone, ic, n, word, sub) => {
      const inner = `<span class="sb-ic">${icon(ic)}</span><span class="sb-n">${n}</span><span class="sb-tx"><span class="sb-w">${word}</span><span class="sb-s">${sub}</span></span>`, c = `sbadge ${tone} ${n ? "" : "zero"}`;
      if (!key) return `<a class="${c}" href="/hosts" data-go title="Alle Clients ansehen">${inner}</a>`;
      return `<button class="${c}" type="button" data-only="${key}" aria-pressed="${only === key}" ${n ? "" : "disabled"} title="${only === key ? "Wieder alles zeigen" : `Nur „${word}“ zeigen`}">${inner}</button>`;
    };
    const offN = down.filter((h) => h.state === "offline").length, pkgs = int(t.all_pkgs);
    const badges = `<div class="sgroups">
      <section class="sgroup two"><h2>${plural(on.length, "Client", "Clients")}</h2><div class="sbadges">
        ${badge("", "ok", "check", on.length - down.length - fresh0.length, "Online", "erreichbar")}
        ${badge("down", "crit", "x", down.length, "Fehler", offN && offN === down.length ? "offline" : offN ? `${offN} offline` : down.length ? "Prüfung fehlgeschlagen" : "oder offline")}</div></section>
      <section class="sgroup three"><h2>Updatestand${pkgs ? ` <span class="sg-sub">${plural(pkgs, "Paketupdate", "Paketupdates")} offen</span>` : ""}</h2><div class="sbadges">
        ${badge("", "ok", "check", okN, "Aktuell", "keine Updates")}
        ${badge("updates", "info", "download", upd.length, "Updates", "ohne Sicherheit")}
        ${badge("security", "warn", "shield", sec.length, "Sicherheit", int(t.sec_pkgs) ? plural(int(t.sec_pkgs), "Update", "Updates") : "nichts offen")}</div></section></div>`;
    // what is neither good nor bad: one quiet line, only what there is
    const off = hosts.length - on.length;
    const more = [fresh0.length ? `${plural(fresh0.length, "Client", "Clients")} noch nicht geprüft` : "", off ? `${plural(off, "Client", "Clients")} deaktiviert` : ""].filter(Boolean);

    const line = (h) => {
      const [first = "", ...rest] = openReasons(h), href = `/hosts/${enc(h.id)}`, info = [h.job ? `${KIND[h.job.kind] || h.job.kind} ${h.job.state === "running" ? "läuft" : "wartet"}` : "", h.last_error, ...rest].filter(Boolean).join(" · ");
      const when = h.job ? `${pill(h.job.state === "running" ? "Läuft" : "Wartet", "blue", true, h.job.state === "running")}`
        : h.state === "offline" ? "wenn erreichbar" : h.frozen ? `<span title="Sperrzeit bis ${esc(h.frozen)}">Sperre bis ${esc(h.frozen.slice(0, 6))}</span>` : h.next_window ? esc(fmtNext(h.next_window)) : "von Hand";
      const btn = h.job || h.state === "offline" ? "" : h.security && !isDown(h) ? `<button class="ib" type="button" data-sec="${esc(h.id)}" title="Sicherheitsupdates installieren" aria-label="Sicherheitsupdates auf ${esc(h.name)} installieren">${icon("download")}</button>`
        : isDown(h) ? `<button class="ib" type="button" data-scan="${esc(h.id)}" title="Erneut prüfen" aria-label="${esc(h.name)} erneut prüfen">${icon("refresh")}</button>` : "";
      return `<tr class="row-link" data-href="${href}"><td class="ds-st">${openPill(h)}</td>${dashClient(h.id, h.name, h.os)}<td class="ds-name"><a class="t-main row-main" href="${href}" data-go title="${esc(first)}">${esc(first)}</a></td>
        <td class="ds-msg">${dashText(info)}</td><td class="ds-when" title="Richtlinie ${esc(h.group_name)}: ${esc((MODES[h.group_mode] || MODES.off)[0])}">${when}</td><td class="act">${btn}</td></tr>`;
    };
    const byUrgency = (a, b) => int(b.security) - int(a.security) || (b.eol === "eol") - (a.eol === "eol") || int(b.vulns.critical) - int(a.vulns.critical) || int(b.updates) - int(a.updates) || byName(a, b);
    const parts = OPEN_PARTS.map(([w, dot]) => [w, dot, []]);
    for (const h of on) { const i = OPEN_PARTS.findIndex(([, , fits]) => fits(h)); if (i >= 0 && (!only || match[only](h))) parts[i][2].push(h); }
    const open = parts.filter(([, , l]) => l.length), nOpen = open.reduce((n, [, , l]) => n + l.length, 0);
    const openPanel = `<div class="panel flush"><div class="panel-head"><div class="panel-title">${{ down: "Clients mit Fehler", updates: "Clients mit Updates", security: "Clients mit Sicherheitsupdates" }[only] || "Offene Punkte"} <span class="muted small">${nOpen}</span></div>
        ${only ? `<button class="btn gray sm" type="button" data-only="">${icon("x")} Filter aufheben</button>` : `<a class="btn gray sm" href="/hosts" data-go>Alle Clients</a>`}</div>
        ${nOpen ? `<div class="dash-scroll" tabindex="0" role="region" aria-label="Offene Punkte"><table class="dash-tab pt-tab pt-one">${dashHead(["Status", "Client", "Offen", "Details", "Nächster Lauf"])}${open.map(([w, dot, l]) =>
    `<tbody>${only ? "" : `<tr class="ds-group"><th colspan="6" scope="rowgroup"><span class="sdot ${dot}" aria-hidden="true"></span>${w}</th></tr>`}${l.sort(byUrgency).map(line).join("")}</tbody>`).join("")}</table></div>`
    : okN ? `<div class="dash-ok">${icon("check")}<b>Alles aktuell</b><span>Kein Client hat offene Updates, keiner braucht einen Neustart.</span></div>` : `<div class="rows"><div class="row muted">Die erste Prüfung läuft oder wartet noch.</div></div>`}</div>`;

    // planned: one line per maintenance window and policy
    const wins = new Map();
    for (const u of o.upcoming || []) { const k = `${u.start}|${u.group}`; if (!wins.has(k)) wins.set(k, []); wins.get(k).push(u); }
    const planPanel = !wins.size ? "" : `<div class="panel flush"><div class="panel-head"><div class="panel-title">Geplante Installationen <span class="muted small">${wins.size}</span></div><a class="btn gray sm" href="/calendar" data-go>Wartungskalender</a></div>
      ${dashTable(["Wann", "Richtlinie", "Umfang", "Clients", "Neustart"], [...wins.values()].map((l) => `<tr class="row-link" data-href="/calendar"><td class="ds-st ds-time">${esc(fmtNext(l[0].start))}</td><td class="ds-dev"><b>${esc(l[0].group)}</b></td>
        <td class="ds-name"><a class="t-main row-main" href="/calendar" data-go>${plural(l.reduce((n, u) => n + int(u.packages), 0), "Paket", "Pakete")} auf ${plural(l.length, "Client", "Clients")}</a></td><td class="ds-msg">${dashText(l.map((u) => u.host).join(", "))}</td>
        <td class="ds-when">${l.some((u) => u.reboot) ? "falls nötig" : "nein"}</td><td class="act"></td></tr>`))}</div>`;

    const jobs = [...(o.running || []), ...(o.recent || [])].slice(0, DASH_ROWS);
    const jobPanel = `<div class="panel flush"><div class="panel-head"><div class="panel-title">Letzte Aufträge</div><a class="btn gray sm" href="/jobs" data-go>Alle Aufträge</a></div>
      ${jobs.length ? dashTable(["Status", "Client", "Auftrag", "Ergebnis", "Zeit"], jobs.map((j) => { const when = j.ended || j.started || j.created; return `<tr class="row-link" data-job="${int(j.id)}"><td class="ds-st">${jobPill(j.state)}</td>${dashClient(j.host_id, j.host_name)}
        <td class="ds-name"><button class="t-main row-main" type="button">${esc(KIND[j.kind] || j.kind)}</button></td><td class="ds-msg">${dashText(j.summary || "")}</td><td class="ds-when" title="${esc(fmtTime(when, true))}">${esc(fmtAgo(when))}</td><td class="act"></td></tr>`; }))
    : `<div class="rows"><div class="row muted">Noch keine Installationen oder Neustarts.</div></div>`}</div>`;

    const idOf = new Map(hosts.map((h) => [h.name, h.id])), all = o.events || [], evs = all.filter((ev) => evFilter === "all" || ev.severity !== "info");
    const evPanel = `<div class="panel flush"><div class="panel-head"><div class="panel-title">Letzte 24 Stunden <span class="muted small">${evs.length}</span></div>
        <div class="seg" role="group" aria-label="Ereignisse filtern">${[["all", "Alle"], ["warn", "Nur Probleme"]].map(([k, l]) => `<button type="button" data-evf="${k}" aria-pressed="${evFilter === k}">${l}</button>`).join("")}</div></div>
      ${evs.length ? dashTable(["Status", "Quelle", "Ereignis", "Details", "Zeit"], evs.slice(0, DASH_ROWS).map((ev) => { const [l, tn] = EVSEV[ev.severity] || EVSEV.info, id = idOf.get(ev.source), href = id ? `/hosts/${enc(id)}` : "/events";
    return `<tr class="row-link" data-href="${href}"><td class="ds-st">${pill(l, ev.severity === "info" ? "" : tn)}</td>${dashClient(id, ev.source)}<td class="ds-name"><a class="t-main row-main" href="${href}" data-go>${esc(ev.title)}</a></td>
        <td class="ds-msg">${dashText(ev.body || "")}</td><td class="ds-when" title="${esc(fmtTime(ev.ts, true))}">${esc(fmtAgo(ev.ts))}</td><td class="act"></td></tr>`; }))
    : `<div class="rows"><div class="row muted">${all.length ? "Keine Warnungen oder Fehler in den letzten 24 Stunden." : "In den letzten 24 Stunden ist nichts passiert."}</div></div>`}
      <a class="dash-more" href="/events" data-go>Alle Ereignisse</a></div>`;

    // a refresh keeps the place in the list (and the keyboard focus on it); another filter starts at the top
    const was = qs(".dash-scroll", el), top = was && was.dataset.only === only ? was.scrollTop : 0, focused = !!was && document.activeElement === was;
    el.innerHTML = `<div class="dash">${pageHead("Übersicht", `${state.instance ? esc(state.instance) + " · " : ""}<span title="${esc(fmtTime(t.last_scan, true))}">Zuletzt geprüft ${esc(fmtAgo(t.last_scan))}</span>`, actions)}${badges}
      ${more.length ? `<div class="dash-meta">${more.map((m) => `<span>${m}</span>`).join('<span aria-hidden="true">·</span>')}</div>` : ""}${outlookRow(o, hosts)}${openPanel}${planPanel}${jobPanel}${evPanel}</div>`;
    const box = qs(".dash-scroll", el);
    if (box) { box.dataset.only = only; box.scrollTop = top; if (focused) box.focus({ preventScroll: true }); }
    // redraw after a click and keep the keyboard focus on the control (or on the first badge button)
    const redraw = async (sel) => { await draw(false); const x = qs(sel, el) || qs(".sbadge:not(:disabled)", el); if (x) x.focus({ preventScroll: true }); };
    qsa("[data-only]", el).forEach((b) => b.onclick = () => { const prev = only; only = b.dataset.only === only ? "" : b.dataset.only; redraw(`.sbadge[data-only="${only || prev}"]`); });
    qsa("[data-evf]", el).forEach((b) => b.onclick = () => { evFilter = b.dataset.evf; lsSet("pk95patch-dash-ev", evFilter); redraw(`[data-evf="${evFilter}"]`); });
    qs("[data-add]", el).onclick = addHost;
    qs("[data-scanall]", el).onclick = (e) => run(e.currentTarget, async () => {
      const r = await POST("/api/hosts/bulk", { ids: on.map((h) => h.id), action: "scan" });
      toast(`${plural(r.queued, "Prüfung", "Prüfungen")} gestartet.`);
      await draw(true);
    });
    qsa("[data-scan]", el).forEach((b) => b.onclick = () => run(b, async () => { await POST("/api/hosts/bulk", { ids: [b.dataset.scan], action: "scan" }); await draw(true); }, "Prüfung gestartet."));
    qsa("[data-sec]", el).forEach((b) => b.onclick = () => {
      const h = hosts.find((x) => x.id === b.dataset.sec);
      confirmDialog({ title: `Sicherheitsupdates auf ${h.name} installieren?`, text: `${plural(int(h.security), "Paket", "Pakete")} laut letzter Prüfung. Ausschlüsse der Richtlinie gelten, es wird nicht neu gestartet.`, button: "Installieren", tone: "", ic: "download" })
        .then((yes) => yes && run(b, async () => { await POST(`/api/hosts/${enc(h.id)}/upgrade`, { mode: "security", reboot: false }); await draw(true); }, `Sicherheitsupdates für ${h.name} beauftragt.`));
    });
    bindJobs(el, () => draw(true));
    bindRowLinks(el);
  };
  el.innerHTML = pageHead("Übersicht", "Lade …");
  await draw(false);
  every(15000, token, () => draw(false));
};

async function addHost() {
  const [g, s] = await Promise.all([GET("/api/groups"), GET("/api/settings")]);
  hostDialog(null, g.groups, s.public_key, (h) => go(`/hosts/${enc(h.id)}`));
}

// ---------- hosts ----------
const HFILTERS = [["all", "Alle"], ["todo", "Handlungsbedarf"], ["security", "Sicherheitsupdates"], ["updates", "Mit Updates"], ["vulns", "Kritische Lücken"], ["eol", "Support-Ende"], ["reboot", "Neustart"], ["error", "Fehler"]];
const needsAttention = (h) => !h.disabled && (isDown(h) || ["security", "eol"].includes(h.state) || h.reboot || h.eol === "eol" || int(h.vulns.critical) > 0);
const hostMatches = (h, f) => f === "all" || (f === "todo" ? needsAttention(h) :
  f === "security" ? h.security > 0 : f === "updates" ? h.updates > 0 : f === "reboot" ? h.reboot : f === "error" ? !h.disabled && isDown(h) :
  f === "vulns" ? int(h.vulns.critical) + int(h.vulns.high) > 0 : f === "eol" ? !!h.eol : true);
const hRank = (h) => h.disabled ? HRANK.disabled : isDown(h) ? HRANK.error : HRANK[h.state] || 0;
const hostOrder = (a, b) => hRank(b) - hRank(a) || int(b.vulns.critical) - int(a.vulns.critical) || int(b.vulns.high) - int(a.vulns.high) || byName(a, b);
// eolCell: support column of the server list – ended and ending soon told apart
const eolCell = (h) => !h.eol ? (h.scanned ? '<span class="muted">in Ordnung</span>' : '<span class="muted">—</span>') :
  `${pill(h.eol === "eol" ? "Ohne Support" : "Endet bald", h.eol === "eol" ? "rose" : "amber")}<div class="t-sub">${esc([...(h.eol_items || []), ...(h.soon_items || [])].slice(0, 2).join(", "))}</div>`;
const vulnCell = (h) => !h.scanned ? '<span class="muted">—</span>' : vulnInfo(h.vulns, h.assessed);

// ---- clients list: grouping, sorting, one-line rows ----
const GROUPBY = [["", "Nicht gruppieren"], ["site", "Nach Standort"], ["group", "Nach Richtlinie"], ["state", "Nach Zustand"], ["os", "Nach System"]];
const HSORT = {
  urgency: ["Zustand", hostOrder],
  name: ["Name", byName],
  updates: ["Updates", (a, b) => int(b.security) - int(a.security) || int(b.updates) - int(a.updates) || byName(a, b)],
  vulns: ["Lücken", (a, b) => int(b.vulns.critical) - int(a.vulns.critical) || int(b.vulns.high) - int(a.vulns.high) || byName(a, b)],
  scanned: ["Geprüft", (a, b) => int(a.scanned) - int(b.scanned) || byName(a, b)],
};
// osShort: "Debian GNU/Linux 12 (bookworm)" → "Debian 12", "Ubuntu 22.04.4 LTS" → "Ubuntu 22.04 LTS"
const osShort = (h) => (h.os || "").replace(" GNU/Linux", "").replace(/\s*\([^)]*\)\s*$/, "").replace(/(\d+\.\d+)\.\d+/, "$1");
// the colour bucket of a client in the group health bar
const hBucket = (h) => h.disabled ? "off" : isDown(h) || h.state === "eol" ? "bad" : h.state === "security" ? "sec" : h.state === "updates" ? "upd" : h.state === "ok" ? "ok" : "off";
const HBUCKETS = [["bad", "Fehler, offline oder ohne Support"], ["sec", "mit Sicherheitsupdates"], ["upd", "mit Updates"], ["ok", "aktuell"], ["off", "neu oder deaktiviert"]];
function groupHosts(list, by) {
  const name = (h) => by === "site" ? h.site || "" : by === "group" ? h.group_name : by === "state" ? (HSTATE[h.disabled ? "disabled" : h.state] || HSTATE.new)[0] : osShort(h) || "Unbekannt";
  const m = new Map();
  for (const h of list) { const k = name(h); if (!m.has(k)) m.set(k, []); m.get(k).push(h); }
  const worst = (hs) => Math.max(...hs.map(hRank));
  return [...m].map(([k, hs]) => ({ key: k || "-", name: k || (by === "site" ? "Ohne Standort" : "–"), hosts: hs, rank: worst(hs) }))
    .sort((a, b) => (a.key === "-") - (b.key === "-") || b.rank - a.rank || a.name.localeCompare(b.name, "de"));
}
function groupHead(g, by, open, sel) {
  const chosen = g.hosts.filter((h) => sel.has(h.id)).length;
  const n = {}; g.hosts.forEach((h) => { const b = hBucket(h); n[b] = (n[b] || 0) + 1; });
  const tip = HBUCKETS.filter(([b]) => n[b]).map(([b, l]) => `${n[b]} ${l}`).join(", ");
  const bar = HBUCKETS.filter(([b]) => n[b]).map(([b]) => `<span class="hb-${b}" style="flex:${n[b]}"></span>`).join("");
  const sec = g.hosts.filter((h) => h.security > 0).length, bad = n.bad || 0, reb = g.hosts.filter((h) => h.reboot).length;
  const note = [bad ? `<span class="bad">${plural(bad, "Problem", "Probleme")}</span>` : "", sec ? `<span class="warn-ink">${sec} mit Sicherheitsupdates</span>` : "", reb ? `${reb} Neustart nötig` : ""].filter(Boolean).join(", ") || (n.upd ? `${n.upd} mit Updates` : '<span class="muted">alles aktuell</span>');
  return `<tr class="grp-row"><td class="cb-col"><label class="sv-cb"><input type="checkbox" data-gsel="${esc(g.key)}" aria-label="Alle in ${esc(g.name)} auswählen"></label></td>
    <td colspan="7"><button type="button" class="grp-tog" data-gtog="${esc(g.key)}" aria-expanded="${open}">${icon("chevron-down", "sm")}<b>${esc(g.name)}</b><span class="grp-n">${!open && chosen ? `${chosen} von ${g.hosts.length} ausgewählt` : g.hosts.length}</span>
      <span class="grp-bar" role="img" aria-label="${esc(tip)}" title="${esc(tip)}">${bar}</span><span class="grp-note">${note}</span></button></td></tr>`;
}
function hostLine(h, by, sel) {
  const os = osShort(h) || (h.state === "new" ? "noch nicht geprüft" : "");
  const extra = by !== "site" ? h.site || "" : "";
  const tip = [h.address, TRANSPORT[h.transport], virtLabel(h), h.pve ? [pveLabel(h.pve), h.pve.unknown ? "Gäste und Aufgaben unbekannt" : h.pve.product === "pve" ? pveGuests(h.pve) : "", pveTasks(h.pve)].filter(Boolean).join(", ") : "", h.site].filter(Boolean).join(" – ");
  const st = h.job ? `<span class="hl-job"><span class="spinner sm"></span> ${esc(KIND[h.job.kind] || h.job.kind)} ${h.job.state === "running" ? "läuft" : "wartet"}</span>` : h.rebooting ? `<span class="hl-job"><span class="spinner sm"></span> Neustart läuft</span>` : hostPill(h.disabled ? "disabled" : h.state);
  const pol = `${esc(h.group_name)}${h.frozen ? ` ${icon("lock", "sm")}` : ""}`;
  const polTip = `${(MODES[h.group_mode] || MODES.off)[0]}${h.frozen ? `, Sperrzeit bis ${h.frozen}` : ""}${h.next_window ? `, nächstes Fenster ${fmtNext(h.next_window)}` : ""}`;
  const upd = !h.scanned ? '<span class="muted">—</span>' : h.updates ? `<b>${int(h.updates)}</b>${h.security ? ` <span class="warn-ink small">${int(h.security)} Sich.</span>` : ""}` : '<span class="muted">0</span>';
  const eol = !h.eol ? (h.scanned ? '<span class="muted">ok</span>' : '<span class="muted">—</span>') : `<span title="${esc([...(h.eol_items || []), ...(h.soon_items || [])].join(", "))}">${pill(h.eol === "eol" ? "Ohne Support" : "Endet bald", h.eol === "eol" ? "rose" : "amber")}</span>`;
  return `<tr class="dt-row ${HTONE[!h.disabled && isDown(h) ? "error" : h.state] || ""} ${h.disabled ? "off" : ""}" data-href="/hosts/${enc(h.id)}">
    <td class="cb-col"><label class="sv-cb"><input type="checkbox" data-sel="${esc(h.id)}" ${sel.has(h.id) ? "checked" : ""} aria-label="${esc(h.name)} auswählen"></label></td>
    <td data-l="Client" class="hl-name" title="${esc(tip)}"><a class="t-main" href="/hosts/${enc(h.id)}" data-go>${esc(h.name)}</a><span class="hl-os">${esc(os)}${extra ? `<span class="hl-site"> – ${esc(extra)}</span>` : ""}</span>
      ${!h.disabled && h.last_error ? `<div class="small bad hl-err" title="${esc(h.last_error)}">${esc(h.last_error)}</div>` : ""}</td>
    <td data-l="Zustand"><span class="hl-state">${st}${h.reboot && !h.rebooting ? `<span class="tag hl-reboot" title="Ein Neustart ist nötig, damit die Updates wirken">${icon("power", "sm")}Neustart</span>` : ""}</span></td>
    <td data-l="Richtlinie" class="small" title="${esc(polTip)}">${pol}</td>
    <td data-l="Updates" class="num nowrap">${upd}</td>
    <td data-l="Lücken">${vulnCell(h)}</td>
    <td data-l="Support">${eol}</td>
    <td data-l="Geprüft" class="small nowrap muted" title="${esc(fmtTime(h.scanned, true))}${h.last_upgrade ? ` – Updates ${esc(fmtAgo(h.last_upgrade))}` : ""}">${esc(fmtAgo(h.scanned))}</td></tr>`;
}

PAGES["/hosts"] = async (el, token) => {
  const qp = new URLSearchParams(location.search);
  let filter = HFILTERS.some(([k]) => k === qp.get("filter")) ? qp.get("filter") : lsGet("pk95patch-hf") || "all";
  let q = "", group = "", site = qp.get("site") || (qp.has("filter") ? "" : lsGet("pk95patch-site")) || ""; // a link to a filter means all sites
  let by = lsGet("pk95patch-hby"), sort = lsGet("pk95patch-hsort") || "urgency";
  const coll = new Set(JSON.parse(lsGet("pk95patch-hcoll") || "[]"));
  const sel = new Set();
  let data = await GET("/api/hosts");
  if (token !== pageToken) return;
  el.innerHTML = pageHead("Clients", "Alle angemeldeten Clients – Server, PCs, VMs und Container – mit ihrem Update-Stand. Klick auf einen Client zeigt Details, Pakete und Verlauf.",
    `<a class="btn gray" href="/agents" data-go>${icon("download")} Agent installieren</a><button class="btn" type="button" data-add>${icon("plus")} Per SSH hinzufügen</button>`) +
    `<div class="rp-bar"><div class="seg" role="group" aria-label="Filter" data-filters></div>
      <input type="search" placeholder="Suchen …" aria-label="Clients suchen" data-q style="max-width:240px">
      <select aria-label="Richtlinie" data-group style="width:auto"></select>
      <select aria-label="Standort" data-site style="width:auto" hidden></select>
      <select aria-label="Gruppieren" data-by style="width:auto">${GROUPBY.map(([k, l]) => `<option value="${k}">${l}</option>`).join("")}</select></div>
    <div class="bulk-bar" data-bulk hidden></div><div data-list>${loadingPanel()}</div>`;
  qs("[data-add]", el).onclick = addHost;
  const bysel = qs("[data-by]", el);
  if (by === null) by = (data.sites || []).length > 1 ? "site" : ""; // one site: grouping by it shows nothing
  bysel.value = by;
  bysel.onchange = () => { by = bysel.value; lsSet("pk95patch-hby", by); draw(); };
  qs("[data-q]", el).oninput = (e) => { q = e.target.value.trim().toLowerCase(); draw(); };
  const gsel = qs("[data-group]", el);
  gsel.onchange = () => { group = gsel.value; draw(); };
  const ssel = qs("[data-site]", el);
  ssel.onchange = () => { site = ssel.value; lsSet("pk95patch-site", site); draw(); };
  let siteKey = null;
  // filter buttons and the policy select are built once; the 20-s refresh only updates counts
  qs("[data-filters]", el).innerHTML = HFILTERS.map(([k, l]) => `<button type="button" data-f="${k}">${l} <span class="seg-n"></span></button>`).join("");
  qsa("[data-f]", el).forEach((b) => b.onclick = () => { filter = b.dataset.f; lsSet("pk95patch-hf", filter); draw(); });
  let groupsKey = "";
  const reload = async () => { data = await GET("/api/hosts"); if (token === pageToken) draw(); };
  const poll = () => { every(() => ((data.hosts || []).some((h) => h.job) ? 4000 : 20000), token, reload); };
  const refresh = async () => { await reload(); poll(); }; // after an action: fast refresh at once
  const draw = () => {
    const hosts = data.hosts || [];
    const key = (data.groups || []).map((g) => g.id + g.name).join("|");
    if (key !== groupsKey && document.activeElement !== gsel) {
      groupsKey = key;
      gsel.innerHTML = `<option value="">Alle Richtlinien</option>` + (data.groups || []).map((g) => `<option value="${esc(g.id)}" ${g.id === group ? "selected" : ""}>${esc(g.name)}</option>`).join("");
    }
    const sites = data.sites || [];
    if (site && site !== "-" && !sites.includes(site)) site = "";
    if (sites.join("|") !== siteKey && document.activeElement !== ssel) {
      siteKey = sites.join("|");
      ssel.hidden = sites.length < 2;
      ssel.innerHTML = `<option value="">Alle Standorte</option>` + sites.map((c) => `<option value="${esc(c)}" ${c === site ? "selected" : ""}>${esc(c)}</option>`).join("") + `<option value="-" ${site === "-" ? "selected" : ""}>Ohne Standort</option>`;
    }
    qsa("[data-f]", el).forEach((b) => {
      b.setAttribute("aria-pressed", String(b.dataset.f === filter));
      qs(".seg-n", b).textContent = String(hosts.filter((h) => hostMatches(h, b.dataset.f)).length);
    });
    const list = hosts.filter((h) => hostMatches(h, filter) && (!group || h.group_id === group) &&
      (!site || (site === "-" ? !h.site : (h.site || "").toLowerCase() === site.toLowerCase())) &&
      (!q || [h.name, h.address, h.os, h.group_name, h.site, ...(h.software || [])].join(" ").toLowerCase().includes(q)))
      .sort(hostOrder);
    prunePick(sel, list.map((h) => h.id)); // actions hit only what the filters show (a closed group tells how many are chosen)
    const box = qs("[data-list]", el);
    if (!hosts.length) { box.innerHTML = `<div class="panel">${empty("Noch keine Clients", "Agent installieren oder einen Client per SSH hinzufügen.", "", "server")}</div>`; drawBulk(); return; }
    if (!list.length) { box.innerHTML = `<div class="panel">${empty("Keine Treffer", "Filter oder Suche ändern.", "", "search")}</div>`; drawBulk(); return; }
    list.sort(HSORT[sort] ? HSORT[sort][1] : hostOrder);
    const groups = by ? groupHosts(list, by) : [{ key: "", name: "", hosts: list }];
    const th = (k, l, cls = "") => `<th class="${cls}"><button type="button" class="th-sort" data-sort="${k}" aria-pressed="${sort === k}">${l}${sort === k ? icon("chevron-down", "sm") : ""}</button></th>`;
    box.innerHTML = `<div class="panel flush"><div class="table-wrap"><table class="resp host-table hl-compact"><thead><tr>
      <th class="cb-col"><label class="sv-cb"><input type="checkbox" data-all aria-label="Alle auswählen"></label></th>${th("name", "Client")}${th("urgency", "Zustand")}<th>Richtlinie</th>${th("updates", "Updates", "num")}${th("vulns", "Lücken")}<th>Support</th>${th("scanned", "Geprüft")}</tr></thead>
      ${groups.map((g) => {
        const open = !by || !coll.has(by + ":" + g.key);
        return `<tbody>${by ? groupHead(g, by, open, sel) : ""}${open ? g.hosts.map((h) => hostLine(h, by, sel)).join("") : ""}</tbody>`;
      }).join("")}
      </table></div></div><p class="muted small" style="margin:8px 16px">${list.length} von ${hosts.length} Clients${by ? `, ${plural(groups.length, "Gruppe", "Gruppen")} – <button type="button" class="linkish" data-collall>${groups.every((g) => coll.has(by + ":" + g.key)) ? "alle ausklappen" : "alle einklappen"}</button>` : ""}</p>`;
    bindRowLinks(box);
    const all = qs("[data-all]", box);
    // marks sets the boxes of all and of the groups: checked, or half when only some are chosen
    const marks = () => [[all, list], ...qsa("[data-gsel]", box).map((c) => [c, groups.find((x) => x.key === c.dataset.gsel).hosts])].forEach(([c, hs]) => {
      const n = hs.filter((h) => sel.has(h.id)).length;
      c.checked = n === hs.length; c.indeterminate = n > 0 && n < hs.length;
    });
    marks();
    all.onchange = () => { list.forEach((h) => all.checked ? sel.add(h.id) : sel.delete(h.id)); draw(); };
    qsa("[data-sel]", box).forEach((c) => c.onchange = () => { c.checked ? sel.add(c.dataset.sel) : sel.delete(c.dataset.sel); marks(); drawBulk(); });
    qsa("[data-gsel]", box).forEach((c) => c.onchange = () => { const g = groups.find((x) => x.key === c.dataset.gsel); g.hosts.forEach((h) => c.checked ? sel.add(h.id) : sel.delete(h.id)); draw(); });
    qsa("[data-gtog]", box).forEach((b) => b.onclick = () => { const k = by + ":" + b.dataset.gtog; coll.has(k) ? coll.delete(k) : coll.add(k); lsSet("pk95patch-hcoll", JSON.stringify([...coll])); draw(); });
    qsa("[data-sort]", box).forEach((b) => b.onclick = () => { sort = b.dataset.sort; lsSet("pk95patch-hsort", sort); draw(); });
    const ca = qs("[data-collall]", box);
    if (ca) ca.onclick = () => { const shut = !groups.every((g) => coll.has(by + ":" + g.key)); groups.forEach((g) => shut ? coll.add(by + ":" + g.key) : coll.delete(by + ":" + g.key)); lsSet("pk95patch-hcoll", JSON.stringify([...coll])); draw(); };
    drawBulk();
  };
  const drawBulk = () => {
    const bar = qs("[data-bulk]", el);
    bar.hidden = !sel.size;
    if (!sel.size) return;
    bar.innerHTML = `<b>${plural(sel.size, "Client", "Clients")} ausgewählt</b>
      <button class="btn gray sm" type="button" data-b="scan">${icon("refresh")} Prüfen</button>
      <button class="btn gray sm" type="button" data-b="security">${icon("shield")} Sicherheitsupdates installieren</button>
      <button class="btn gray sm" type="button" data-b="all">${icon("download")} Alle Updates installieren</button>
      <button class="btn gray sm" type="button" data-b="group">${icon("calendar")} Richtlinie ändern</button>
      <button class="btn gray sm" type="button" data-b="site">${icon("user")} Standort</button>
      <button class="btn gray sm" type="button" data-b="reboot">${icon("power")} Neu starten</button>
      <button class="btn ghost sm" type="button" data-b="none">Auswahl aufheben</button>`;
    qsa("[data-b]", bar).forEach((b) => b.onclick = () => bulkAction(b, b.dataset.b));
  };
  const bulkAction = async (btn, a) => {
    const hosts = (data.hosts || []).filter((h) => sel.has(h.id)), ids = hosts.map((h) => h.id), names = `<b>${esc(nameList(hosts.map((h) => h.name)))}</b>`;
    if (a === "none") { sel.clear(); draw(); return; }
    if (a === "group") {
      formDialog({ title: "Richtlinie ändern", ic: "calendar", text: `${plural(ids.length, "Client", "Clients")} in eine andere Update-Richtlinie verschieben.`,
        fields: [{ name: "group_id", label: "Richtlinie", type: "select", options: (data.groups || []).map((g) => [g.id, `${g.name} – ${(MODES[g.mode] || MODES.off)[0]}`]) }],
        submit: async (v) => { await POST("/api/hosts/group", { ids, group_id: v.group_id }); toast("Richtlinie geändert."); await refresh(); } });
      return;
    }
    if (a === "site") {
      formDialog({ title: "Standort setzen", ic: "user", text: `Für ${plural(ids.length, "Client", "Clients")}. Leer lassen entfernt den Standort.`,
        fields: [{ name: "site", label: "Standort", list: "dl-site", wide: true }],
        extra: `<datalist id="dl-site">${(data.sites || []).map((c) => `<option value="${esc(c)}">`).join("")}</datalist>`,
        submit: async (v) => { await POST("/api/hosts/site", { ids, site: v.site }); toast("Gespeichert."); await refresh(); } });
      return;
    }
    if (a === "reboot" && !(await confirmDialog({ title: `${plural(ids.length, "Client", "Clients")} neu starten?`, text: bulkRebootText(hosts), button: "Neu starten", ic: "power" }))) return;
    if ((a === "security" || a === "all") && !(await confirmDialog({ title: `${a === "security" ? "Sicherheitsupdates" : "Alle Updates"} auf ${plural(ids.length, "Client", "Clients")} installieren?`, text: `${names}<br>Ausschlüsse der jeweiligen Richtlinie gelten. Es wird nicht neu gestartet.`, button: "Installieren", tone: "", ic: "download" }))) return;
    const body = a === "scan" || a === "reboot" ? { ids, action: a } : { ids, action: "upgrade", mode: a, reboot: false };
    await run(btn, async () => {
      const r = await POST("/api/hosts/bulk", body);
      toast(`${plural(r.queued, "Auftrag", "Aufträge")} erstellt.${r.skipped && r.skipped.length ? " Übersprungen: " + r.skipped.join("; ") : ""}`, r.skipped && r.skipped.length ? "error" : "ok");
      sel.clear();
      await refresh();
    });
  };
  draw();
  poll();
};

// ---------- host detail ----------
const HTABS = [["updates", "Updates", "download"], ["software", "Wichtige Pakete", "box"], ["vulns", "Sicherheitslücken", "shield"], ["containers", "Container", "apps"], ["apps", "Anwendungen", "globe"], ["history", "Verlauf", "list"], ["packages", "Alle Pakete", "archive"]];
// container update states: label, pill tone
const CTSTATE = { update: ["neues Image", "amber"], current: ["aktuell", "green"], pinned: ["per Digest fest", ""], private: ["privat – nicht prüfbar", ""],
  local: ["lokal gebaut", ""], unknown: ["Prüfung fehlgeschlagen", "rose"], unchecked: ["noch nicht geprüft", ""] };
const ctPill = (v) => { const [l, t] = CTSTATE[v.update] || [v.update, ""]; return `<span title="${esc(v.detail || "")}">${pill(l, t)}</span>`; };
const ctKey = (v) => (v.host_id || "") + "|" + (v.target || "");
// prunePick drops from a selection what is not on the page any more: nobody sees that it is still chosen
const prunePick = (set, keys) => { const on = new Set(keys); for (const k of [...set]) if (!on.has(k)) set.delete(k); };
// containerTable: rows of containers; checkboxes for Compose services (pick: Set of "host|target")
function containerTable(list, pick, withHost) {
  return `<div class="table-wrap"><table class="resp"><thead><tr><th class="cb-col"></th>${withHost ? "<th>Client</th>" : ""}<th>Container</th><th>Image</th><th>Compose</th><th>Zustand</th><th>Image-Stand</th></tr></thead><tbody>
    ${list.map((v) => { const key = ctKey(v); return `<tr><td class="cb-col">${v.target ? `<label class="sv-cb"><input type="checkbox" data-ct="${esc(key)}" ${pick.has(key) ? "checked" : ""} aria-label="${esc(v.name)} auswählen"></label>` : ""}</td>
      ${withHost ? `<td data-l="Client"><a href="/hosts/${enc(v.host_id)}#containers" data-go>${esc(v.host)}</a></td>` : ""}
      <td data-l="Container"><b>${esc(v.name)}</b></td><td data-l="Image" class="mono small">${esc(v.image)}</td>
      <td data-l="Compose" class="small">${v.project ? `${esc(v.project)} / ${esc(v.service)}` : '<span class="muted" title="Mit docker run gestartet – PK95 Patch kann ihn nicht neu erstellen">docker run</span>'}</td>
      <td data-l="Zustand" class="small">${esc(v.state)}</td><td data-l="Image-Stand">${ctPill(v)}</td></tr>`; }).join("")}</tbody></table></div>`;
}
// updateContainers: one docker job per client for the picked containers; after gets those that were ordered
async function updateContainers(list, after) {
  const services = [...new Map(list.map((v) => [ctKey(v), v])).values()], n = services.length;
  if (!n || !(await confirmDialog({ title: `${n === 1 ? "Container" : n + " Container"} aktualisieren?`, text: `<b>${esc(nameList(services.map((v) => `${v.target} (${v.host})`)))}</b><br>Je Dienst: neues Image laden (docker compose pull), Container neu erstellen (docker compose up -d). Der Dienst ist dabei kurz nicht erreichbar. Daten in Volumes bleiben erhalten.`, button: "Aktualisieren", tone: "", ic: "download" }))) return;
  const ok = [], failed = [];
  for (const [id, vs] of groupBy(services, (v) => v.host_id)) {
    try { await POST(`/api/hosts/${enc(id)}/docker`, { targets: vs.map((v) => v.target) }); ok.push(...vs); }
    catch (e) { if (e.told) return; failed.push(`${vs[0].host}: ${e.message}`); }
  }
  if (failed.length) toast(`${ok.length ? "Nicht überall beauftragt. " : ""}${failed.join("; ")}`, "error");
  else toast("Aktualisierung beauftragt.");
  if (ok.length && after) after(ok);
}

// ---------- web applications (WordPress, Nextcloud, Nextcloud AIO) ----------
const APPKIND = { wordpress: "WordPress", nextcloud: "Nextcloud", aio: "Nextcloud AIO" };
// appTargetLabel: "wordpress:/var/www/x" → "WordPress /var/www/x"
const appTargetLabel = (t) => { const i = t.indexOf(":"); return i < 0 ? (APPKIND[t] || t) : `${APPKIND[t.slice(0, i)] || t.slice(0, i)} ${t.slice(i + 1)}`; };
// appWhat: what an update would bring ("7.0.7 → 7.1.5, 3 Plugins, 1 Theme")
function appWhat(a) {
  const parts = [];
  if (a.new) parts.push(`Version ${a.new}`);
  if (a.plugins > 0) parts.push(a.kind === "nextcloud" ? plural(a.plugins, "App", "Apps") : plural(a.plugins, "Plugin", "Plugins"));
  if (a.themes > 0) parts.push(plural(a.themes, "Theme", "Themes"));
  if (a.images > 0) parts.push(plural(a.images, "Container-Image", "Container-Images"));
  return parts.join(", ");
}
function appState(a) {
  if (a.blocked) return `<span title="${esc(a.blocked)}">${pill("nicht möglich", "rose")}</span>`;
  if (a.update) return pill("Update verfügbar", "amber");
  return a.plugins < 0 && a.kind === "wordpress" ? `<span title="${esc(a.hint || "")}">${pill("Kern aktuell", "green")}</span>` : pill("aktuell", "green");
}
// appTable: the applications of one host (withHost: of all hosts, links instead of buttons)
function appTable(list, busy, withHost) {
  return `<div class="table-wrap"><table class="resp app-table"><thead><tr>${withHost ? "<th>Client</th>" : ""}<th>Anwendung</th><th>Version</th><th>Neu</th><th>Support</th><th>Zustand</th><th></th></tr></thead><tbody>
    ${list.map((a) => `<tr>${withHost ? `<td data-l="Client"><a href="/hosts/${enc(a.host_id)}#apps" data-go>${esc(a.host)}</a></td>` : ""}
      <td data-l="Anwendung"><b>${esc(a.label)}</b>${a.name ? ` <span class="muted small">${esc(a.name.replace(/^https?:\/\//, ""))}</span>` : ""}${a.path ? `<div class="t-sub mono">${esc(a.path)}</div>` : ""}${a.blocked ? `<div class="t-sub bad">${esc(a.blocked)}</div>` : a.hint ? `<div class="t-sub">${esc(a.hint)}</div>` : ""}</td>
      <td data-l="Version" class="mono small">${esc(a.version || "—")}</td>
      <td data-l="Neu" class="small">${esc(appWhat(a)) || '<span class="muted">—</span>'}</td>
      <td data-l="Support" class="nowrap">${a.eol && EOLS[a.eol.state] ? `${eolPill(a.eol)}${a.eol.eol ? ` <span class="t-sub inline">${a.eol.state === "eol" ? "seit" : "bis"} ${esc(fmtDate(a.eol.eol))}</span>` : ""}` : '<span class="muted">—</span>'}</td>
      <td data-l="Zustand">${appState(a)}</td>
      <td class="nowrap" style="text-align:right">${withHost ? "" : `<button class="btn ${a.update ? "" : "gray"} sm" type="button" data-appupd="${esc(a.target)}" ${a.blocked || busy ? "disabled" : ""}>${icon("download")} Aktualisieren…</button>`}</td></tr>`).join("")}</tbody></table></div>`;
}
// appDialog: update one application (scope; Nextcloud AIO: its backup first)
function appDialog(host, a, after) {
  const what = { wordpress: ["Nur WordPress selbst", "WordPress mit Plugins, Themes und Übersetzungen"], nextcloud: ["Nur den Nextcloud-Server", "Server und Nextcloud-Apps"] }[a.kind];
  const how = {
    wordpress: "Vorher sichert PK95 Patch die Datenbank (wp db export, die letzten drei unter /var/backups/pk95patch). Dann WP-CLI als Eigentümer der Dateien: core update, update-db, auf Wunsch Plugins, Themes und Übersetzungen. Danach wird geprüft, ob die Seite noch lädt.",
    nextcloud: "Der Nextcloud-Updater (updater.phar) sichert den Code selbst, aktualisiert und ruft occ upgrade auf – eine Hauptversion nach der anderen. Nextcloud ist dabei im Wartungsmodus. Danach wird geprüft, ob Nextcloud betriebsbereit ist.",
    aio: "Der Mastercontainer aktualisiert alle Nextcloud-AIO-Container (daily-backup.sh mit AUTOMATIC_UPDATES) – ggf. auch sich selbst. Nextcloud ist dabei einige Minuten nicht erreichbar. Danach wird geprüft, ob der Nextcloud-Container läuft.",
  }[a.kind];
  const fields = [];
  if (what) fields.push({ name: "action", label: "Umfang", type: "radio", value: a.plugins > 0 || a.themes > 0 ? "all" : "core", options: [["core", what[0], a.new ? `Version ${a.version} → ${a.new}` : "Version bleibt, wenn es keine neue gibt"], ["all", what[1], appWhat(a) || "nichts Neues bekannt"]] });
  if (a.kind === "aio") fields.push({ name: "backup", label: "Vorher die AIO-Sicherung (Borg) erstellen", type: "checkbox", wide: true, value: !!a.backup, hint: a.backup ? "Container werden dafür gestoppt; das dauert je nach Datenmenge." : "In Nextcloud AIO ist keine Sicherung eingerichtet." });
  formDialog({ title: `${a.label} auf ${host.name} aktualisieren`, text: `${esc(a.name || a.path || "")} – ${esc(how)}`, ic: "download", button: "Aktualisieren", fields,
    onMount: (d) => { const cb = qs('[name="backup"]', d); if (cb && !a.backup) cb.disabled = true; },
    submit: async (v) => {
      await POST(`/api/hosts/${enc(host.id)}/app`, { targets: [a.target], action: v.action || "core", backup: !!v.backup });
      toast("Aktualisierung beauftragt.");
      if (after) after();
    } });
}

// ---------- package history of a client ----------
// plWho: who made the changes of a block. PK95 Patch only when the server has the job (job_id); else what the client's logs tell
function plWho(e) {
  if (e.job_id) return `Auslöser: ${esc(e.trigger || "—")}`;
  if (/unattended-upgrade/.test(e.command || "")) return "unattended-upgrades (automatische Updates des Systems)";
  if (e.source === "apt") return `${e.command ? `<code>${esc(e.command)}</code>` : "apt"}, ${e.user ? `Benutzer ${esc(e.user)}` : "als root"}`;
  if (e.source === "windows") return `Windows Update${e.command ? ` (${esc(e.command)})` : ""}`;
  return { dpkg: "ohne apt-Protokoll (z. B. dpkg oder Grundinstallation)", rpm: "mit dnf oder rpm", scan: "beim Vergleich zweier Prüfungen bemerkt" }[e.source] || "";
}
// plBlocks: one block per job or transaction, in the order of the list (newest first)
function plBlocks(list) {
  const m = new Map();
  for (const e of list) { const k = e.job_id ? "j" + e.job_id : [e.source, e.group, e.since || 0].join("."); if (!m.has(k)) m.set(k, []); m.get(k).push(e); }
  return [...m.entries()];
}
const PL_ROWS = 10;
function plTable(list, open) {
  const clock = (ts) => new Date(ts * 1000).toLocaleTimeString("de-DE");
  const row = (e) => `<tr><td data-l="Zeit" class="small nowrap">${e.since ? '<span class="muted">—</span>' : esc(clock(e.ts))}</td>
    <td data-l="Paket"><span class="mono small pl-name">${esc(e.name)}</span>${e.title && e.title !== e.name ? `<div class="t-sub">${esc(e.title)}</div>` : ""}</td>
    <td data-l="Version" class="mono small">${e.action === "remove" ? `<span class="muted">${esc(e.from || "")}</span>` : e.from ? `<span class="muted">${esc(e.from)} →</span> ${esc(e.to)}` : esc(e.to || "—")}</td>
    <td data-l="Änderung" class="small">${{ install: "neu installiert", remove: '<span class="warn-ink">entfernt</span>', set: "installiert" }[e.action] || "aktualisiert"}</td></tr>`;
  return `<div class="table-wrap"><table class="resp pl-table"><thead><tr><th>Zeit</th><th>Paket</th><th>Version</th><th>Änderung</th></tr></thead>${plBlocks(list).map(([k, es]) => {
    const e = es[0], first = es[es.length - 1], all = open.has(k) || es.length <= PL_ROWS + 2;
    const when = e.since && !e.job_id ? `zwischen ${fmtTime(e.since, true)} und ${fmtTime(e.ts, true)}` : fmtTime(first.ts, true);
    return `<tbody><tr class="ver-row"><th colspan="4" scope="rowgroup"><div class="ver-h"><b>${esc(when)}</b>${e.job_id ? pill("PK95 Patch", "blue") : pill("Extern", "amber")}<span class="pl-who">${plWho(e)}</span>
      <span class="ver-n">${plural(es.length, "Paket", "Pakete")}${e.job_id ? ` <button type="button" class="linkish" data-jobopen="${int(e.job_id)}">Protokoll</button>` : ""}</span></div></th></tr>
      ${(all ? es : es.slice(0, PL_ROWS)).map(row).join("")}${all ? "" : `<tr class="pl-more"><td colspan="4"><button type="button" class="linkish" data-plopen="${esc(k)}">${es.length - PL_ROWS} weitere anzeigen</button></td></tr>`}</tbody>`;
  }).join("")}</table></div>`;
}

PAGES["/hosts/:id"] = async (el, token) => {
  const id = decodeURIComponent(location.pathname.split("/")[2]);
  let tab = HTABS.some(([k]) => k === location.hash.slice(1)) ? location.hash.slice(1) : "updates";
  // the history has two views: package changes (#history) and the jobs of PK95 Patch (#jobs)
  let hist = "packages";
  if (location.hash === "#jobs") { tab = "history"; hist = "jobs"; }
  let plog = null, plBy = "", plQ = "", plSeq = 0, plTimer = 0; // the loaded package changes, their filter
  const plOpen = new Set();
  const loadLog = async (more) => {
    const seq = ++plSeq, last = more && plog && plog.events[plog.events.length - 1];
    const n = await GET(`/api/hosts/${enc(id)}/changes?by=${plBy}&q=${enc(plQ)}${last ? `&before=${last.ts}.${last.id}` : ""}`);
    if (token !== pageToken || seq !== plSeq) return;
    plog = last ? { ...n, events: [...plog.events, ...n.events] } : n;
    if (tab !== "history" || hist !== "packages") return;
    const f = document.activeElement, pos = f && f.matches("[data-plq]") ? f.selectionStart : -1, typed = pos >= 0 ? f.value : "";
    draw();
    if (pos >= 0) { const q = qs("[data-plq]", el); q.value = typed; q.focus(); q.setSelectionRange(pos, pos); }
  };
  const needLog = () => { if (tab === "history" && hist === "packages" && !plog) loadLog().catch(toastErr); };
  const pick = new Set(), ctPick = new Set();
  let r = await GET(`/api/hosts/${enc(id)}`);
  if (token !== pageToken) return;
  let pkgs = null, pkgQ = "", vulnAll = "fix"; // fix | high | all
  let live = null, done = null; // the running job (with its log so far), the one that just ended
  // syncJob loads the running job, or the result of the one that ran before (prev: its brief)
  const syncJob = async (prev) => {
    const jb = r.detail.row.job;
    try {
      if (jb) { live = await GET(`/api/jobs/${enc(jb.id)}`); done = null; }
      else if (live || prev) { done = await GET(`/api/jobs/${enc((live && live.id) || prev.id)}`); live = null; }
    } catch (e) { /* keep the last view */ }
  };
  const draw = () => keepFocus(el, paint);
  const paint = () => {
    const d = r.detail, h = d.host, row = d.row, inv = d.inv || {}, g = d.group || {}, rk = d.risk || {};
    const isWin = (inv.os || {}).id === "windows";
    const up = inv.upgradable || [];
    prunePick(pick, up.filter((u) => !(d.blocked || {})[u.name]).map((u) => u.name)); // installed or blocked meanwhile
    prunePick(ctPick, (d.containers || []).map(ctKey));
    const findings = [];
    for (const sw of rk.software || []) for (const f of sw.vulns || []) findings.push({ ...f, sw });
    const shownF = findings.filter((f) => vulnAll === "all" || (vulnAll === "high" ? SRANK[f.severity] >= 4 : !!f.fixed));
    const actions = `<button class="btn gray" type="button" data-scan ${h.disabled || row.job ? "disabled" : ""}>${icon("refresh")} Jetzt prüfen</button>
      <button class="btn" type="button" data-upgrade ${h.disabled || !up.length || row.job ? "disabled" : ""}>${icon("download")} Updates installieren</button>
      ${inv.pve && inv.pve.product === "pve" ? `<a class="btn gray" href="/proxmox" data-go title="Knoten über den Proxmox-Patchplan aktualisieren und neu starten">${icon("sync")} Patchplan</a>` : ""}
      <button class="btn gray" type="button" data-reboot ${h.disabled ? "disabled" : ""} title="Client neu starten">${icon("power")}</button>
      <button class="btn gray" type="button" data-edit title="Bearbeiten">${icon("pencil")}</button>
      <button class="btn gray" type="button" data-del title="Client entfernen" aria-label="Client entfernen">${icon("trash")}</button>`;
    const sub = [inv.os && inv.os.name, virtLabel(inv) || (inv.kernel && `${isWin ? "Build" : "Kernel"} ${inv.kernel}`), h.transport === "ssh" ? `SSH ${h.user}@${h.address}${h.port && h.port !== 22 ? ":" + h.port : ""}` : TRANSPORT[h.transport]].filter(Boolean).map(esc).join(" · ");
    const notes = [];
    const jb = row.job;
    if (jb) {
      const j = live && live.id === jb.id ? live : null;
      const tail = j && j.output ? j.output.trimEnd().split("\n").slice(-14).join("\n") : "";
      const what = KIND[jb.kind] || jb.kind;
      const head = jb.state === "running" ? `${esc(what)} läuft${jb.started ? ` seit ${esc(fmtDur(jb.started, Math.floor(Date.now() / 1000)))}` : ""}` : `${esc(what)} wartet`;
      notes.push(`<div class="panel job-live"><div class="panel-head"><div class="panel-title"><span class="spinner"></span> ${head}</div><button class="btn gray sm" type="button" data-jobopen="${int(jb.id)}">${icon("list")} Ganzes Protokoll</button></div>
        ${jb.state === "queued" ? `<p class="panel-intro">${h.transport === "agent" ? "Der Agent holt den Auftrag beim nächsten Kontakt ab – meist innerhalb weniger Sekunden." : "Der Auftrag startet gleich."}</p>` : ""}
        ${tail ? `<pre class="job-tail">${esc(tail)}</pre>` : jb.state === "running" ? `<p class="panel-intro muted">Noch keine Ausgabe – ${h.transport === "agent" ? "ältere Agents melden das Protokoll erst am Ende." : "gleich geht es los."}</p>` : ""}</div>`);
    } else if (done && (done.state === "ok" || done.state === "failed" || done.state === "canceled")) {
      notes.push(callout(done.state === "ok" ? "green" : done.state === "failed" ? "red" : "yellow", `${KIND[done.kind] || done.kind} ${done.state === "ok" ? "abgeschlossen" : done.state === "failed" ? "fehlgeschlagen" : "abgebrochen"}`, esc(done.summary || ""),
        `<button class="btn gray sm" type="button" data-jobopen="${int(done.id)}">${icon("list")} Protokoll</button><button class="ib" type="button" data-donex title="Ausblenden" aria-label="Ausblenden">${icon("x")}</button>`));
    }
    if (row.last_error) notes.push(callout("red", "Letzte Prüfung fehlgeschlagen", esc(row.last_error), /Host-Schlüssel/.test(row.last_error) ? `<button class="btn gray sm" type="button" data-resetkey>${icon("key")} Schlüssel zurücksetzen</button>` : ""));
    if (row.state === "offline") notes.push(callout("red", "Agent ohne Kontakt", `Letzter Kontakt ${esc(fmtAgo(row.last_seen))}. Läuft der Dienst? <code>systemctl status pk95patch-agent</code>`));
    if (row.rebooting) notes.push(`<div class="panel job-live"><div class="panel-head"><div class="panel-title"><span class="spinner"></span> Neustart läuft – ausgelöst ${esc(fmtTime(row.rebooting, true))}</div></div>
      <p class="panel-intro" style="padding:0 16px 14px">Sobald der Client wieder erreichbar ist, prüft PK95 Patch ihn neu (nach etwa einer Minute) – dann verschwinden die Hinweise zu Neustart und alten Diensten.</p></div>`);
    else if (row.reboot) notes.push(callout("yellow", "Neustart erforderlich", `Seit dem letzten Update braucht der Client einen Neustart${(inv.reboot_pkgs || []).length ? ` (wegen ${esc(inv.reboot_pkgs.join(", "))})` : inv.reboot === "kernel" ? " – ein neuerer Kernel ist installiert" : ""}.` +
      (d.reboot_hold ? ` <b>Automatisch nicht:</b> ${esc(d.reboot_hold)}` : g.reboot === "needed" && g.mode !== "off" ? " Die Richtlinie startet ihn im nächsten Wartungsfenster neu." : "")));
    if ((inv.repo_issues || []).includes("enterprise-unauthorized")) notes.push(callout("yellow", "Proxmox-Enterprise-Repository ohne Abo",
      "<code>apt update</code> bekommt von enterprise.proxmox.com „401 Unauthorized“ – Updates aus diesem Repository fehlen. Entweder ein Abo eintragen oder das Enterprise-Repo deaktivieren und <code>pve-no-subscription</code> aktivieren (Knoten → Updates → Repositories)."));
    const deadRepos = (inv.repo_issues || []).filter((x) => x.startsWith("fetch-failed:")).map((x) => x.slice(13));
    if (deadRepos.length) notes.push(callout("yellow", deadRepos.length > 1 ? "Paketquellen nicht erreichbar" : "Paketquelle nicht erreichbar",
      `${esc(deadRepos.join(", "))} – dafür gilt der letzte bekannte Stand, neue Updates von dort fehlen.`));
    if (inv.pve && inv.pve.product === "pve" && g.mode === "security") notes.push(callout("yellow", "„Nur Sicherheitsupdates“ auf einem Proxmox-Knoten",
      "Die Proxmox-Paketquellen haben keine eigene Security-Quelle – Pakete wie pve-manager, qemu-server oder der Kernel werden so nie installiert. Für Proxmox-Knoten die Richtlinie „Alle Updates“ (full-upgrade) verwenden."));
    if ((inv.removals || []).length) notes.push(callout("yellow", "Das Upgrade entfernt Pakete", `full-upgrade würde ${esc(inv.removals.join(", "))} entfernen (meist ersetzte Pakete). Proxmox-Kernpakete entfernt PK95 Patch nie – dann bricht es ab.`));
    if (rk.os && rk.os.state === "eol") notes.push(callout("red", "Betriebssystem ohne Support", `${esc(inv.os.name)} bekommt ${rk.os.eol ? `seit ${esc(fmtDate(rk.os.eol))} ` : ""}keine Sicherheitsupdates mehr. Ein Upgrade auf eine aktuelle Version ist nötig.`));
    if (rk.os && rk.os.state === "soon") notes.push(callout("yellow", "Support des Betriebssystems endet bald", `${esc(inv.os.name)} bekommt nur noch bis ${esc(fmtDate(rk.os.eol))} Sicherheitsupdates. Upgrade einplanen.`));
    if ((inv.kept_back || []).length) {
      const fp = inv.full_plan, can = fp && fp.install.length > 0;
      const heldKept = inv.kept_back.filter((n) => (inv.held || []).includes(n)), others = inv.kept_back.filter((n) => !heldKept.includes(n));
      let text;
      if (heldKept.length) {
        text = `${esc(heldKept.join(", "))} ${heldKept.length === 1 ? "ist" : "sind"} auf dem Client gesperrt (<code>apt-mark hold</code>)${others.length ? ` – deshalb bleibt auch ${esc(others.join(", "))} zurück (braucht die neue Version davon)` : ""}. ` +
          "Wurde die Sperre absichtlich gesetzt – etwa weil eine neue Version Probleme macht –, so lassen. Sonst die Sperre aufheben; danach gibt es hier die Vorschau für das Full-Upgrade.";
      } else {
        text = `${esc(inv.kept_back.join(", "))} – brauchen neue Abhängigkeiten oder eine Paketentfernung (<code>apt full-upgrade</code>) und werden deshalb nicht automatisch installiert.` +
          (can ? ` Full-Upgrade laut Vorschau: ${plural(fp.install.length, "Paket", "Pakete")} installieren${fp.remove.length ? `, <b>${plural(fp.remove.length, "Paket", "Pakete")} entfernen</b> (${esc(fp.remove.join(", "))})` : ", nichts entfernen"}.` :
            fp ? " Auch ein full-upgrade installiert sie derzeit nicht – meist fehlt in den Paketquellen eine passende Version (etwas Geduld beim Hersteller)." : " Nach der nächsten Prüfung gibt es hier eine Vorschau.") +
          (!can ? "" : d.policy && d.policy.full ? ` <b>Die Richtlinie installiert sie im nächsten Fenster mit.</b>` : g.mode === "all" ? ` Automatisch: Richtlinie <a href="/policies" data-go>${esc(g.name)}</a> → „Zurückgehaltene Pakete“.` : "");
      }
      notes.push(callout("yellow", "Zurückgehaltene Updates", text,
        h.disabled || row.job ? "" : heldKept.length ? `<button class="btn gray sm" type="button" data-unhold>${icon("lock")} Sperre aufheben…</button>` : can ? `<button class="btn gray sm" type="button" data-full>${icon("download")} Full-Upgrade…</button>` : ""));
    }
    const rs = row.rebooting ? [] : inv.restart || []; // a restart is underway: they come back fresh
    if (rs.length) {
      const free = rs.filter((x) => !x.protected), prot = rs.filter((x) => x.protected);
      notes.push(callout("yellow", "Dienste laufen mit altem Code", `${free.length ? `${esc(free.map((x) => x.unit.replace(/\.service$/, "")).join(", "))} ${free.length === 1 ? "nutzt" : "nutzen"} noch ersetzte Bibliotheken oder Programme – erst nach einem Neustart des Dienstes wirken die Updates.` : ""}` +
        (prot.length ? ` ${free.length ? "Außerdem" : "Betroffen sind"} ${esc(prot.map((x) => x.unit.replace(/\.service$/, "")).join(", "))} (geschützt – ${row.reboot ? "der anstehende Neustart erledigt das" : "per Neustart oder von Hand"}).` : ""),
        free.length && !h.disabled ? `<button class="btn gray sm" type="button" data-restart>${icon("refresh")} Dienste neu starten…</button>` : ""));
    }
    if ((inv.auto || []).length && g.mode !== "off") notes.push(callout("yellow", "Zweite Update-Automatik aktiv", `Auf dem Client ist zusätzlich ${esc(inv.auto.join(", "))} eingeschaltet. Beides gleichzeitig kann sich in die Quere kommen (Paketsperre).`));
    const tabBody = {
      updates: () => {
        const prev = d.policy && g.mode !== "off" ? `<p class="panel-intro" style="padding:12px 16px 0">${icon("calendar", "sm")} Richtlinie <b>${esc(g.name)}</b> (${esc((MODES[g.mode] || MODES.off)[0])}): ${row.frozen ? `<b>Sperrzeit bis ${esc(row.frozen)}</b> – bis dahin nichts automatisch; danach ` : ""}${d.policy.next ? `im nächsten Fenster <b>${esc(fmtNext(d.policy.next))}</b> ` : ""}${d.policy.packages.length ? `${plural(d.policy.packages.length, "Paket", "Pakete")} installieren${d.policy.full ? ` (full-upgrade${(d.policy.remove || []).length ? `, entfernt ${esc(d.policy.remove.join(", "))}` : ""})` : ""}` : "nichts zu installieren"}${d.policy.held.length ? ` · ausgeschlossen: ${esc(d.policy.held.join(", "))}` : ""}${(d.policy.docker || []).length && !d.policy.docker_next ? `; Container aktualisieren: ${esc(d.policy.docker.join(", "))}` : ""}${(d.policy.apps || []).length && !d.policy.apps_next ? `; Anwendungen aktualisieren: ${esc(d.policy.apps.map(appTargetLabel).join(", "))}` : ""}.${d.policy.ring ? (d.policy.ring.paused ? ` <b class="warn-ink">Rollout angehalten:</b> ${esc(d.policy.ring.paused)}` : d.policy.ring.waiting.length ? ` Rollout nach <b>${esc(d.policy.ring.after)}</b>: ${plural(d.policy.ring.waiting.length, "Update wartet", "Updates warten")} noch (${esc(d.policy.ring.waiting.slice(0, 6).join(", "))}${d.policy.ring.waiting.length > 6 ? " …" : ""}).` : "") : ""}</p>` :
          `<p class="panel-intro" style="padding:12px 16px 0">Richtlinie <b>${esc(g.name)}</b>: nur melden – Updates werden nicht automatisch installiert. <a href="/policies" data-go>Richtlinie ändern</a></p>`;
        if (!row.scanned) return `<div class="panel">${empty("Noch nicht geprüft", "Die erste Prüfung läuft oder wartet auf den Agent.", "", "clock")}</div>`;
        if (!up.length) return `<div class="panel flush">${prev}${empty("Alles aktuell", `Keine Updates verfügbar (Stand ${esc(fmtTime(row.scanned, true))}).`, "", "check")}</div>`;
        const sorted = [...up].sort((a, b) => (b.security - a.security) || a.name.localeCompare(b.name));
        return `<div class="panel flush">${prev}<div class="panel-head" style="padding-top:8px"><div class="panel-title">${plural(up.length, "Update", "Updates")} <span class="muted small">${up.filter((u) => u.security).length} Sicherheit</span></div>
          <div class="actions"><button class="btn gray sm" type="button" data-pick-sec>Sicherheitsupdates auswählen</button><button class="btn sm" type="button" data-install-sel ${pick.size ? "" : "disabled"}>${icon("download")} Auswahl installieren${pick.size ? ` (${pick.size})` : ""}</button></div></div>
          <div class="table-wrap"><table class="resp"><thead><tr><th class="cb-col"></th><th>Paket</th><th>Installiert</th><th>Neu</th><th>Art</th><th>Quelle</th><th></th></tr></thead><tbody>
          ${sorted.map((u) => { const bl = (d.blocked || {})[u.name]; return `<tr class="${bl ? "row-blocked" : ""}"><td class="cb-col"><label class="sv-cb"><input type="checkbox" data-pick="${esc(u.name)}" ${pick.has(u.name) ? "checked" : ""} ${bl ? "disabled" : ""} aria-label="${esc(u.name)} auswählen"></label></td>
            <td data-l="Paket" class="mono small"><b>${esc(u.name)}</b>${u.title && u.title !== u.name ? `<div class="t-sub" style="font-family:var(--font)">${esc(u.title)}</div>` : ""}${(inv.held || []).includes(u.name) ? ' <span class="tag">apt-mark hold</span>' : ""}${bl ? ` <span class="pill rose" title="${esc(bl.text)}">${icon("lock", "sm")} gesperrt</span><div class="t-sub">${esc(bl.text)}${bl.until ? ` · bis ${esc(fmtDay(bl.until))}` : ""}</div>` : ""}</td>
            <td data-l="Installiert" class="mono small">${esc(u.current || (isWin ? "—" : "neu"))}</td><td data-l="Neu" class="mono small">${esc(u.new)}</td>
            <td data-l="Art">${u.security ? `${pill("Sicherheit", "amber")}${u.advisory ? `<div class="t-sub">${esc(u.advisory)}${u.severity ? " · " + esc(u.severity) : ""}</div>` : ""}` : '<span class="muted small">Reguläres Update</span>'}</td>
            <td data-l="Quelle" class="small muted">${esc(u.origin || "")}</td>
            <td class="nowrap">${bl ? `<button class="btn gray sm" type="button" data-unblock="${esc(bl.id)}" title="Sperre aufheben">${icon("lock", "sm")} Freigeben</button>` : `<button class="ib" type="button" data-block="${esc(u.name)}" title="Dieses Update sperren" aria-label="${esc(u.name)} sperren">${icon("lock", "sm")}</button>`}</td></tr>`; }).join("")}</tbody></table></div></div>`;
      },
      software: () => {
        const sws = rk.software || [];
        if (!sws.length) return `<div class="panel">${empty(row.scanned ? "Keine bekannte Software erkannt" : "Noch nicht geprüft", "PK95 Patch erkennt u. a. PHP, MySQL, MariaDB, PostgreSQL, Nginx, Apache, OpenSSL, OpenSSH, Redis, Node.js, Docker und den Kernel.", "", "box")}</div>`;
        return `<div class="panel flush"><div class="table-wrap"><table class="resp"><thead><tr><th>Software</th><th>Version</th><th>Update</th><th>Support</th><th>Lücken</th><th>Pakete</th></tr></thead><tbody>
          ${sws.map((s) => `<tr><td data-l="Software"><b>${esc(s.name)}</b> <span class="muted">${esc(s.cycle)}</span><div class="t-sub">${esc(s.category)}</div></td>
            <td data-l="Version" class="mono small">${esc(s.upstream)}<div class="t-sub">${esc(s.version)}</div></td>
            <td data-l="Update" class="small">${swUpdate(s, (s.packages || []).filter((n) => (inv.kept_back || []).includes(n)), (inv.kept_back || []).filter((n) => (inv.held || []).includes(n)), (t, c) => `<div class="t-sub ${c}">${esc(t)}</div>`)}</td>
            <td data-l="Support">${eolPill(s.eol)}${eolSub(s.eol)}</td>
            <td data-l="Lücken">${s.id === "kernel" ? '<span class="muted small" title="Für den Kernel gibt es tausende Einträge – maßgeblich sind seine Sicherheitsupdates.">über Kernel-Updates</span>' : s.category === "Web-Anwendung" ? '<span class="muted small">siehe Anwendungen</span>' : vulnInfo(swVulns(s), s.checked)}</td>
            <td data-l="Pakete" class="small mono">${esc((s.packages || []).join(", "))}</td></tr>`).join("")}</tbody></table></div>
          <p class="muted small" style="margin:8px 16px 16px">${riskNote(rk, inv)}</p></div>`;
      },
      vulns: () => {
        if (rk.updated && !rk.online) return `<div class="panel">${empty("Abgleich ausgeschaltet", "Sicherheitslücken werden nicht abgefragt. Einschalten unter <a href=\"/settings\" data-go>Einstellungen</a>.", "", "shield")}</div>`;
        if (!rk.updated) return `<div class="panel">${empty("Noch nicht abgeglichen", rk.error ? riskNote({ ...rk, online: true }, inv) : "Nach der ersten Prüfung gleicht PK95 Patch die wichtigen Pakete mit der Schwachstellen-Datenbank OSV ab.", "", "shield")}</div>`;
        if (!rk.ecosystem) return `<div class="panel">${empty("Für dieses System nicht verfügbar", `Die Schwachstellen-Datenbank kennt ${esc(inv.os && inv.os.name || "dieses System")} nicht. Sicherheitsupdates erkennt PK95 Patch trotzdem über den Paketmanager.`, "", "shield")}</div>`;
        if (!row.assessed && !findings.length) return `<div class="panel">${empty("Nicht abgeglichen", riskNote(rk, inv), "", "shield")}</div>`;
        return `<div class="panel flush">${row.assessed && !row.incomplete ? "" : `<div style="padding:16px 16px 0">${callout("yellow", "Nicht vollständig abgeglichen", "Hier stehen nur die bisher bekannten Lücken, es können welche fehlen.")}</div>`}<div class="panel-head"><div class="panel-title">${plural(findings.length, "bekannte Lücke", "bekannte Lücken")} <span class="muted small">${findings.filter((f) => f.fixed).length} per Update behebbar</span></div>
          <div class="seg" role="group">${[["fix", "Per Update behebbar"], ["high", "Kritisch & hoch"], ["all", "Alle"]].map(([k, l]) => `<button type="button" data-va="${k}" aria-pressed="${vulnAll === k}">${l}</button>`).join("")}</div></div>
          ${shownF.length ? vulnTable(shownF.map((f) => ({ ...f, software: f.sw.name, pkg: f.sw.source, upgrade: f.sw.upgrade }))) : `<div style="padding:0 16px 16px">${empty(vulnAll === "fix" ? "Nichts per Update zu beheben" : "Keine kritischen oder hohen Lücken", findings.length ? `${plural(findings.filter((f) => !f.fixed).length, "Lücke hat", "Lücken haben")} noch keinen Fix der Distribution – unter „Alle“ zu sehen.` : "Für die erkannten Pakete sind keine Lücken bekannt.", "", "check")}</div>`}
          <p class="muted small" style="margin:8px 16px 16px">${riskNote(rk, inv)}</p></div>`;
      },
      containers: () => {
        const list = d.containers || [];
        if (!list.length) return `<div class="panel">${empty("Keine Container", inv.pkgmgr ? "Auf diesem Client läuft kein Docker – oder es meldet keine Container." : "", "", "apps")}</div>`;
        const ups = list.filter((v) => v.update === "update").length;
        return `<div class="panel flush"><div class="panel-head" style="padding-top:12px"><div class="panel-title">${plural(list.length, "Container", "Container")} <span class="muted small">${ups ? plural(ups, "mit neuem Image", "mit neuem Image") : "alle Images aktuell oder nicht prüfbar"}</span></div>
          <div class="actions"><button class="btn sm" type="button" data-ctupd disabled>${icon("download")} Auswahl aktualisieren</button></div></div>
          <p class="panel-intro" style="padding:0 16px 4px">${icon("calendar", "sm")} Richtlinie <a href="/policies" data-go>${esc(g.name)}</a>: ${!g.docker ? "aktualisiert Container nicht automatisch." : `${d.policy.docker_next ? `eigenes Docker-Fenster, nächstes <b>${esc(fmtNext(d.policy.docker_next))}</b>` : d.policy.next ? `im Paket-Fenster <b>${esc(fmtNext(d.policy.next))}</b>, nach den Updates` : "im Paket-Fenster"} – ${(d.policy.docker || []).length ? `aktualisiert ${esc(d.policy.docker.join(", "))}` : "derzeit nichts zu aktualisieren"}.`}</p>
          <p class="panel-intro" style="padding:0 16px 8px">Ob ein neues Image vorliegt, fragt PK95 Patch die Registry (Docker Hub, ghcr.io …) nach dem Stand des Tags. Aktualisieren geht für Compose-Dienste; mit <code>docker run</code> gestartete Container bitte von Hand neu erstellen.</p>
          ${containerTable(list, ctPick, false)}</div>`;
      },
      apps: () => {
        const list = d.apps || [];
        if (!list.length) return `<div class="panel">${empty("Keine Anwendungen", "Gesucht wird nach WordPress und Nextcloud unter /var/www, /srv, /home, /usr/share/nginx und /opt sowie nach Nextcloud AIO.", "", "globe")}</div>`;
        const pol = d.policy.apps || [];
        return `<div class="panel flush"><div class="panel-head" style="padding-top:12px"><div class="panel-title">${plural(list.length, "Anwendung", "Anwendungen")} <span class="muted small">${list.filter((a) => a.update).length ? plural(list.filter((a) => a.update).length, "mit Update", "mit Update") : "alles aktuell oder nicht prüfbar"}</span></div></div>
          <p class="panel-intro" style="padding:0 16px 4px">${icon("calendar", "sm")} Richtlinie <a href="/policies" data-go>${esc(g.name)}</a>: ${!g.apps ? "aktualisiert Anwendungen nicht automatisch." : `${d.policy.apps_next ? `eigenes Fenster, nächstes <b>${esc(fmtNext(d.policy.apps_next))}</b>` : d.policy.next ? `im Paket-Fenster <b>${esc(fmtNext(d.policy.next))}</b>, nach den Updates` : "im Paket-Fenster"} – ${pol.length ? `aktualisiert ${esc(pol.map(appTargetLabel).join(", "))}` : "derzeit nichts zu aktualisieren"}${g.apps === "all" ? " (mit Plugins, Themes und Apps)" : ""}.`}</p>
          ${appTable(list, !!row.job || h.disabled)}</div>`;
      },
      history: () => {
        const jobs = d.jobs || [];
        const views = `<div class="rp-bar pl-bar"><div class="seg" role="group" aria-label="Verlauf">${[["packages", "Pakete"], ["jobs", "Prüfungen und Aufträge"]].map(([k, l]) => `<button type="button" data-hist="${k}" aria-pressed="${hist === k}">${l}</button>`).join("")}</div>`;
        if (hist === "packages") {
          const n = plog ? plog.own + plog.other : 0;
          const bar = `${views}<div class="seg" role="group" aria-label="Von wem">${[["", "Alle", n], ["own", "PK95 Patch", plog && plog.own], ["other", "Extern", plog && plog.other]].map(([k, l, c]) => `<button type="button" data-plby="${k}" aria-pressed="${plBy === k}">${l}${plog ? ` <span class="pl-c">${int(c)}</span>` : ""}</button>`).join("")}</div>
            <input type="search" placeholder="Paket suchen …" data-plq value="${esc(plQ)}" aria-label="Paket suchen"></div>`;
          if (!plog) return bar + loadingPanel();
          if (!plog.events.length) return `${bar}<div class="panel">${plQ || plBy ? empty("Keine Treffer", plQ ? "Suche oder Filter ändern." : plBy === "own" ? "PK95 Patch hat auf diesem Client noch nichts installiert." : "Alle bekannten Änderungen stammen von PK95 Patch.", "", "search") : empty("Noch kein Paketverlauf", "Er entsteht mit der nächsten Prüfung – auch rückwirkend, soweit die Protokolle des Clients reichen.", "", "list")}</div>`;
          return `${bar}<div class="panel flush">${plTable(plog.events, plOpen)}${plog.more ? `<div class="pl-next"><button type="button" class="btn gray sm" data-plnext>Ältere laden</button></div>` : ""}</div>
            <details class="swm-help"><summary>Woher kommen diese Angaben?</summary><p>${isWin ? "Windows-Updates stammen aus dem Update-Verlauf von Windows (ohne die täglichen Defender-Signaturen). Programme führen kein solches Protokoll: PK95 Patch vergleicht zwei Prüfungen und nennt deshalb nur den Zeitraum." : inv.pkgmgr === "apt" ? "Zeitpunkt und Version stammen aus dem Protokoll des Clients (dpkg.log), Befehl und Benutzer aus dem apt-Verlauf." : "Der Zeitpunkt stammt aus der Paketdatenbank des Clients (rpm), die vorherige Version aus dem Vergleich zweier Prüfungen."} Als „PK95 Patch“ gilt eine Änderung nur, wenn sie zu einem Auftrag dieses Servers gehört. Alles andere ist „Extern“. Der Verlauf reicht höchstens zwei Jahre zurück.</p></details>`;
        }
        if (!jobs.length) return `${views}</div><div class="panel">${empty("Noch keine Aufträge", "", "", "list")}</div>`;
        return `${views}</div><div class="panel flush"><div class="table-wrap"><table class="resp"><thead><tr><th>Zustand</th><th>Auftrag</th><th>Auslöser</th><th>Zeit</th><th>Dauer</th></tr></thead><tbody>
          ${jobs.map((j) => `<tr class="dt-row" data-job="${int(j.id)}" style="cursor:pointer"><td data-l="Zustand">${jobPill(j.state)}</td>
            <td data-l="Auftrag"><button class="t-main row-main" type="button" data-job="${int(j.id)}">${esc(KIND[j.kind] || j.kind)}</button><div class="t-sub">${esc(j.summary || "")}</div></td>
            <td data-l="Auslöser" class="small">${esc(j.trigger || "")}</td><td data-l="Zeit" class="small nowrap">${esc(fmtTime(j.started || j.created, true))}</td>
            <td data-l="Dauer" class="small nowrap">${esc(fmtDur(j.started, j.ended) || "—")}</td></tr>`).join("")}</tbody></table></div></div>`;
      },
      packages: () => {
        if (!pkgs) return loadingPanel();
        const list = pkgs.filter((p) => !pkgQ || p.name.toLowerCase().includes(pkgQ));
        const upm = new Map(up.map((u) => [u.name, u]));
        return `<div class="panel flush"><div class="panel-head"><div class="panel-title">${plural(pkgs.length, "Paket", "Pakete")} installiert</div><input type="search" placeholder="Paket suchen …" data-pq value="${esc(pkgQ)}" style="max-width:260px"></div>
          <div class="table-wrap"><table class="resp"><thead><tr><th>Paket</th><th>Version</th><th>Quellpaket</th><th>Update</th></tr></thead><tbody>
          ${list.slice(0, 800).map((p) => { const u = upm.get(p.name); return `<tr><td data-l="Paket" class="mono small">${esc(p.name)}</td><td data-l="Version" class="mono small">${esc(p.version)}</td><td data-l="Quellpaket" class="mono small muted">${esc(p.source || "")}</td><td data-l="Update" class="mono small">${u ? `${esc(u.new)}${u.security ? " " + pill("Sicherheit", "amber") : ""}` : ""}</td></tr>`; }).join("")}
          </tbody></table></div>${list.length > 800 ? `<p class="muted small" style="margin:8px 16px">Die ersten 800 von ${list.length} – Suche eingrenzen.</p>` : ""}</div>`;
      },
    };
    const conn = h.transport === "ssh" ? `${esc(h.user)}@${esc(h.address)}:${int(h.port || 22)}${h.sudo ? " (sudo)" : ""}${d.fingerprint ? `<div class="t-sub mono">${esc(d.fingerprint)}</div>` : '<div class="t-sub">Host-Schlüssel wird beim ersten Kontakt gespeichert</div>'}` :
      h.transport === "agent" ? `Agent ${esc(h.agent_version || "")}<div class="t-sub">letzter Kontakt ${esc(fmtAgo(row.last_seen))}</div>` : "Simulierter Client (Demo)";
    if (token === pageToken) drawTitle(h.name);
    el.innerHTML = pageHead(`${esc(h.name)} ${hostPill(row.state)}`, sub, actions, ["/hosts", "Clients"]) + notes.join("") +
      `<div class="grid host-facts">
        <div class="panel"><table class="kv">
          <tr><td>Betriebssystem</td><td>${esc(inv.os && inv.os.name || "—")} ${rk.os ? eolPill(rk.os) : ""}${rk.os && rk.os.eol && rk.os.state !== "eol" ? `<div class="t-sub">Support bis ${esc(fmtDate(rk.os.eol))}</div>` : ""}${d.release && !h.disabled ? `<div style="margin-top:6px"><button class="btn gray sm" type="button" data-release ${row.job ? "disabled" : ""}>${icon("rocket")} Auf ${esc(d.release.to_name)} upgraden…</button></div>` : ""}</td></tr>
          <tr><td>${isWin ? "Build" : "Kernel"}</td><td>${inv.container ? `<span class="small">vom Host – ${esc(virtLabel(inv))} ohne eigenen Kernel</span><div class="t-sub mono">${esc(inv.kernel || "")} ${esc(inv.arch || "")}</div>` :
            `<span class="mono small">${esc(inv.kernel || "—")} ${esc(inv.arch || "")}</span>${inv.vm ? `<div class="t-sub">${esc(virtLabel(inv))}</div>` : ""}`}</td></tr>
          <tr><td>Laufzeit</td><td>${inv.uptime ? esc(fmtUptime(inv.uptime)) : "—"}</td></tr>
          <tr><td>Paketverwaltung</td><td>${inv.pkgmgr === "winupdate" ? `Windows Update${up.some((u) => u.origin === "winget") ? " · winget" : ""}` : esc(inv.pkgmgr || "—")}${(inv.held || []).length ? ` <span class="muted small">· gesperrt: ${esc(inv.held.join(", "))}</span>${h.disabled || row.job ? "" : ` <button class="btn gray sm" type="button" data-unhold style="margin-left:6px">Sperre aufheben…</button>`}` : ""}</td></tr>
          ${(inv.hooks || []).length ? `<tr><td>Skripte</td><td>${HOOKPH.map(([ph, l]) => { const hs = inv.hooks.filter((x) => x.phase === ph); return hs.length ? `<div class="small">${l}: ${hs.map((x) => `<code>${esc(x.name)}</code>${x.state === "unsafe" ? ` <span class="pill rose" title="Gehört nicht root bzw. ist für andere änderbar – wird nicht ausgeführt">unsicher</span>` : ""}`).join(", ")}</div>` : ""; }).join("")}</td></tr>` : ""}
          ${inv.pve ? `<tr><td>Proxmox</td><td>${esc(pveLabel(inv.pve))}${inv.pve.product === "pve" ? `<div class="t-sub">${inv.pve.cluster ? `Quorum: ${inv.pve.quorate === "yes" ? "ja" : inv.pve.quorate === "no" ? '<span class="bad">nein</span>' : "unbekannt"} · ` : ""}${inv.pve.unknown ? "Gäste unbekannt" : `${esc(pveGuests(inv.pve) || "keine Gäste")} laufen`}${inv.pve.ceph ? " · Ceph" : ""}${inv.pve.pbs ? " · mit Backup Server" : ""}</div>` : ""}
            <div class="t-sub">${esc(inv.pve.unknown ? "Proxmox antwortet nicht – Gäste und Aufgaben unbekannt" : pveTasks(inv.pve) || "keine laufenden Proxmox-Aufgaben")} (Stand letzte Prüfung)</div></td></tr>` : ""}
        </table></div>
        <div class="panel"><table class="kv">
          <tr><td>Richtlinie</td><td><a href="/policies" data-go>${esc(g.name || "—")}</a> ${modePill(g.mode)}<div class="t-sub">${g.mode && g.mode !== "off" ? esc(windowText(g)) + (row.next_window ? ` · nächstes Fenster ${esc(fmtNext(row.next_window))}` : "") : "Updates nur von Hand"}</div></td></tr>
          <tr><td>Letzte Prüfung</td><td>${row.scanned ? `${esc(fmtTime(row.scanned, true))} <span class="muted small">(${esc(fmtAgo(row.scanned))})</span>` : "—"}</td></tr>
          <tr><td>Letzte Installation</td><td>${row.last_upgrade ? `${esc(fmtTime(row.last_upgrade, true))} <span class="muted small">(${esc(fmtAgo(row.last_upgrade))})</span>` : "—"}</td></tr>
          <tr><td>Verbindung</td><td>${conn}</td></tr>
          ${h.site ? `<tr><td>Standort</td><td><a href="/hosts?site=${enc(h.site)}" data-go>${esc(h.site)}</a></td></tr>` : ""}
        </table></div></div>
      ${h.notes ? `<div class="panel tight"><span class="muted small">Notizen</span><div style="white-space:pre-line">${esc(h.notes)}</div></div>` : ""}
      <div class="tabs" role="tablist">${HTABS.filter(([k]) => (k !== "containers" || (d.containers || []).length) && (k !== "apps" || (d.apps || []).length)).map(([k, l, ic]) => `<button type="button" role="tab" data-tab="${k}" aria-selected="${k === tab}">${icon(ic)}${l}${k === "updates" && up.length ? ` <span class="seg-n">${up.length}</span>` : ""}${k === "containers" && row.docker_updates ? ` <span class="seg-n" title="Container mit neuem Image">${int(row.docker_updates)}</span>` : ""}${k === "apps" && row.app_updates ? ` <span class="seg-n" title="Anwendungen mit Update">${int(row.app_updates)}</span>` : ""}${k === "vulns" && findings.some((f) => f.fixed && SRANK[f.severity] >= 4) ? ` <span class="seg-n" title="kritisch und hoch, per Update behebbar">${findings.filter((f) => f.fixed && SRANK[f.severity] >= 4).length}</span>` : ""}</button>`).join("")}</div>
      <div data-tabbody>${tabBody[tab]()}</div>`;
    qs("[data-scan]", el).onclick = (e) => scanHost(id, e.currentTarget, reload);
    qs("[data-upgrade]", el).onclick = () => upgradeDialog({ id, name: h.name }, inv, [], reload);
    qsa("[data-jobopen]", el).forEach((b) => b.onclick = () => jobDialog(Number(b.dataset.jobopen), reload));
    qsa("[data-hist]", el).forEach((b) => b.onclick = () => { hist = b.dataset.hist; history.replaceState({}, "", hist === "jobs" ? "#jobs" : "#history"); draw(); needLog(); });
    qsa("[data-plby]", el).forEach((b) => b.onclick = () => { plBy = b.dataset.plby; loadLog().catch(toastErr); });
    qsa("[data-plopen]", el).forEach((b) => b.onclick = () => { plOpen.add(b.dataset.plopen); draw(); });
    const pn = qs("[data-plnext]", el);
    if (pn) pn.onclick = () => run(pn, () => loadLog(true));
    const plq = qs("[data-plq]", el);
    if (plq) plq.oninput = () => { plQ = plq.value.trim(); clearTimeout(plTimer); plTimer = setTimeout(() => loadLog().catch(toastErr), 250); };
    qsa("[data-appupd]", el).forEach((b) => b.onclick = () => appDialog({ id, name: h.name }, d.apps.find((a) => a.target === b.dataset.appupd), reload));
    const ctBtn = qs("[data-ctupd]", el);
    if (ctBtn) {
      const sync = () => { ctBtn.disabled = !ctPick.size || !!row.job; ctBtn.innerHTML = `${icon("download")} Auswahl aktualisieren${ctPick.size ? ` (${ctPick.size})` : ""}`; };
      qsa("[data-ct]", el).forEach((c) => c.onchange = () => { if (c.checked) ctPick.add(c.dataset.ct); else ctPick.delete(c.dataset.ct); sync(); });
      ctBtn.onclick = () => updateContainers(d.containers.filter((v) => v.target && ctPick.has(ctKey(v))).map((v) => ({ ...v, host_id: id, host: h.name })), () => { ctPick.clear(); reload(); });
      sync();
    }
    const dx = qs("[data-donex]", el);
    if (dx) dx.onclick = () => { done = null; draw(); };
    const relBtn = qs("[data-release]", el);
    if (relBtn) relBtn.onclick = () => releaseDialog({ id, name: h.name, transport: h.transport }, reload);
    qsa("[data-unhold]", el).forEach((b) => b.onclick = () => unholdDialog({ id, name: h.name }, inv, reload));
    qsa("[data-block]", el).forEach((b) => b.onclick = () => {
      const u = up.find((x) => x.name === b.dataset.block);
      blockDialog({ pattern: u.name, version: noEpoch(u.new), scope: "host:" + id, hostName: h.name, groupId: g.id, groupName: g.name }, reload);
    });
    qsa("[data-unblock]", el).forEach((b) => b.onclick = () => releaseBlock(b.dataset.unblock, reload));
    const rsBtn = qs("[data-restart]", el);
    if (rsBtn) rsBtn.onclick = () => restartDialog({ id, name: h.name }, inv, reload);
    const fullBtn = qs("[data-full]", el);
    if (fullBtn) fullBtn.onclick = () => fullUpgradeDialog({ id, name: h.name }, inv, g, reload);
    qs("[data-reboot]", el).onclick = () => rebootHost({ id, name: h.name, pve: inv.pve, os: inv.os }, reload);
    qs("[data-edit]", el).onclick = () => hostDialog(h, r.groups, r.public_key, reload);
    qs("[data-del]", el).onclick = async () => {
      const agentHint = h.transport === "agent" ? " Deinstalliere danach auch den Agent auf dem Client: <code>pk95patch-agent uninstall</code>. Er läuft sonst weiter, sein Zugang ist aber ungültig." : "";
      if (await confirmDialog({ title: `${h.name} entfernen?`, text: `Zustand, Verlauf und Zugangsdaten des Clients werden gelöscht. Auf dem Client selbst ändert sich nichts.${agentHint}`, button: "Entfernen" })) {
        try { await DEL(`/api/hosts/${enc(id)}`); toast(`${h.name} entfernt.`); go("/hosts"); } catch (e) { toastErr(e); }
      }
    };
    const rk2 = qs("[data-resetkey]", el);
    if (rk2) rk2.onclick = async () => {
      if (await confirmDialog({ title: "Host-Schlüssel zurücksetzen?", text: "Nur wenn der Client wirklich neu installiert wurde. Beim nächsten Kontakt merkt sich PK95 Patch den neuen Schlüssel.", button: "Zurücksetzen", ic: "key" }))
        run(rk2, async () => { await POST(`/api/hosts/${enc(id)}/hostkey/reset`); await POST(`/api/hosts/${enc(id)}/scan`); await reload(); }, "Schlüssel zurückgesetzt, Prüfung gestartet.");
    };
    qsa("[data-tab]", el).forEach((b) => b.onclick = async () => {
      tab = b.dataset.tab; hist = "packages"; history.replaceState({}, "", `#${tab}`); draw(); needLog();
      if (tab === "packages" && !pkgs) { const p = await GET(`/api/hosts/${enc(id)}/packages`); pkgs = p.packages || []; if (token === pageToken && tab === "packages") draw(); }
    });
    const pickBtn = () => { const b = qs("[data-install-sel]", el); if (b) { b.disabled = !pick.size; b.innerHTML = `${icon("download")} Auswahl installieren${pick.size ? ` (${pick.size})` : ""}`; } };
    qsa("[data-pick]", el).forEach((c) => c.onchange = () => { c.checked ? pick.add(c.dataset.pick) : pick.delete(c.dataset.pick); pickBtn(); });
    const ps = qs("[data-pick-sec]", el);
    if (ps) ps.onclick = () => { pick.clear(); up.filter((u) => u.security && !(d.blocked || {})[u.name]).forEach((u) => pick.add(u.name)); qsa("[data-pick]", el).forEach((c) => c.checked = pick.has(c.dataset.pick)); pickBtn(); };
    const is = qs("[data-install-sel]", el);
    if (is) is.onclick = () => upgradeDialog({ id, name: h.name }, inv, [...pick], () => { pick.clear(); reload(); });
    qsa("[data-va]", el).forEach((b) => b.onclick = () => { vulnAll = b.dataset.va; draw(); });
    const pq = qs("[data-pq]", el);
    if (pq) { pq.oninput = () => { pkgQ = pq.value.trim().toLowerCase(); const pos = pq.selectionStart; draw(); const n = qs("[data-pq]", el); n.focus(); n.setSelectionRange(pos, pos); }; }
    bindJobs(el, reload);
  };
  let fetched = false; // a reload that saw a job
  const reload = async () => {
    const prev = r.detail.row.job;
    r = await GET(`/api/hosts/${enc(id)}`);
    if (token !== pageToken) return;
    await syncJob(prev);
    if (token !== pageToken) return;
    draw();
    // an action just queued a job: switch to the fast refresh now, not after the slow interval
    if (r.detail.row.job && !fetched) { fetched = true; poll(); }
  };
  const tick = async () => {
    const wasJob = !!r.detail.row.job, prev = r.detail.row.job;
    if (document.activeElement && document.activeElement.matches("[data-pq], [data-plq]")) return;
    r = await GET(`/api/hosts/${enc(id)}`);
    if (token !== pageToken) return;
    await syncJob(prev);
    if (token !== pageToken) return;
    draw();
    fetched = !!r.detail.row.job;
    if (wasJob && !r.detail.row.job) { if (plog) loadLog().catch(() => {}); pkgs = null; if (tab === "packages") { const p = await GET(`/api/hosts/${enc(id)}/packages`); pkgs = p.packages || []; if (token === pageToken) draw(); } }
  };
  const poll = () => { every(() => (r.detail.row.job || r.detail.row.rebooting ? 3000 : 30000), token, tick); };
  await syncJob(null);
  draw();
  needLog();
  if (tab === "packages") { const p = await GET(`/api/hosts/${enc(id)}/packages`); pkgs = p.packages || []; if (token === pageToken) draw(); }
  fetched = !!r.detail.row.job;
  poll();
};

function riskNote(rk, inv) {
  const parts = [];
  if (!rk.online) parts.push("Abgleich mit Schwachstellen-Datenbank und Support-Daten ist ausgeschaltet (Einstellungen).");
  else {
    if (rk.updated) parts.push(`Abgleich ${fmtAgo(rk.updated)} mit OSV.dev${rk.ecosystem ? ` (${esc(rk.ecosystem)})` : ""} und endoflife.date.`);
    if (rk.partial) parts.push("Noch nicht alle Einträge geladen – der Rest folgt beim nächsten Abgleich.");
    if (rk.error) parts.push(`Fehler: ${esc(rk.error)}`);
  }
  parts.push("Distributionen spielen Sicherheitsfixes oft in ältere Versionen zurück; maßgeblich ist die Paketversion der Distribution.");
  return parts.join(" ");
}

function vulnTable(list) {
  return `<div class="table-wrap"><table class="resp vuln-table"><thead><tr><th>Schwere</th><th>Lücke</th><th>Software</th><th>Behoben in</th></tr></thead><tbody>
    ${list.map((f) => `<tr><td data-l="Schwere">${sevPill(f.severity, f.score)}</td>
      <td data-l="Lücke"><a href="${esc(f.url)}" target="_blank" rel="noopener noreferrer" class="mono small">${esc(f.id)} ${icon("external", "sm")}</a><div class="small">${esc(f.summary || "")}</div></td>
      <td data-l="Software" class="small">${esc(f.software || "")}<div class="t-sub mono">${esc(f.pkg || "")}</div></td>
      <td data-l="Behoben in" class="small">${f.fixed ? `<span class="mono">${esc(f.fixed)}</span>${f.upgrade ? `<div class="t-sub good">Update verfügbar</div>` : ""}` : '<span class="muted">noch kein Fix</span>'}</td></tr>`).join("")}</tbody></table></div>`;
}

// ---------- important software ----------
// order of the software categories in the index (others follow alphabetically)
const SWCAT = ["Web-Anwendung", "Webserver", "Sprache", "Datenbank", "Sicherheit", "System", "Container", "Virtualisierung", "Mail", "Netzwerk", "Browser", "Werkzeug"];
// support bucket of an installation for the version bars: eol, soon, ok, none (not known)
const swSup = (e) => !e.eol || !e.eol.state ? "none" : e.eol.state === "eol" ? "eol" : e.eol.state === "soon" ? "soon" : "ok";
const SWSUP = { eol: [4, "ohne Support"], soon: [3, "Support endet bald"], ok: [2, "unterstützt"], none: [1, "Support unbekannt"] };
const swFix = (e) => int((e.fix_counts || {}).critical) + int((e.fix_counts || {}).high);
// swUpdate: the update of an installation. Without an installable update it is only current when apt holds nothing back
// (kept: its packages held back, holds: the packages on hold on the client).
const swUpdate = (e, kept, holds, sub) => e.upgrade ? `${e.security ? pill("Sicherheit", "amber") : pill("verfügbar", "blue")}${sub(e.upgrade, "mono")}`
  : (kept || []).length ? `<span title="${esc(`Es gibt ein Update für ${kept.join(", ")}, apt installiert es aber nicht.${(holds || []).length ? ` Auf dem Client gesperrt (apt-mark hold): ${holds.join(", ")}` : " Es braucht neue Abhängigkeiten oder eine Paketentfernung."}`)}">${pill("zurückgehalten", "amber")}</span>${(holds || []).length ? sub(`${holds.join(", ")} gesperrt`, "") : ""}`
  : '<span class="muted">aktuell</span>';
// swPkgs: package names of installations – those all of them have (at most two), the rest in the tooltip
function swPkgs(es) {
  const all = [...new Set(es.flatMap((e) => e.packages || []))], common = all.filter((n) => es.every((e) => (e.packages || []).includes(n)));
  const show = (common.length ? common : all).slice(0, 2);
  return show.length ? `<span class="sw-pkg" title="${esc(all.join(", "))}">${esc(show.join(", "))}${all.length > show.length ? ` +${all.length - show.length}` : ""}</span>` : "";
}
// swOrigin: where the package comes from – the distribution or a third-party source
const swOrigin = (es) => !(es[0].packages || []).length || /^(Microsoft )?Windows/.test(es[0].host_os || "") || es[0].category === "Virtualisierung" ? "" : es[0].vendor ? "aus Fremdquelle"
  : `aus ${[...new Set(es.map((e) => (e.host_os || "").replace(/ (GNU\/Linux )?\d.*$/, "") || "der Distribution"))].join(", ")}`;
// swVersions: the versions of one program – clients per version and support state (the same version may be
// supported through the distribution on one client and out of support on another)
function swVersions(items) {
  const m = new Map();
  for (const e of items) {
    const sup = swSup(e), k = e.cycle + "\t" + sup;
    const v = m.get(k) || { cycle: e.cycle, n: 0, sup, until: "" };
    v.n++;
    if (!v.until && e.eol && e.eol.eol) v.until = e.eol.eol;
    m.set(k, v);
  }
  return [...m.values()].sort((a, b) => b.cycle.localeCompare(a.cycle, "de", { numeric: true }) || SWSUP[b.sup][0] - SWSUP[a.sup][0]);
}
// verBar: the versions as one bar – width = clients, colour = support
function verBar(vers, big) {
  const tip = (v) => `${v.cycle}: ${plural(v.n, "Client", "Clients")}, ${SWSUP[v.sup][1]}${v.until ? (v.sup === "eol" ? ` seit ${fmtDate(v.until)}` : ` bis ${fmtDate(v.until)}`) : ""}`;
  return `<span class="vbar${big ? " big" : ""}" role="img" aria-label="${esc(vers.map(tip).join("; "))}">${vers.map((v) =>
    `<span class="vseg s-${v.sup}" style="flex:${v.n}" title="${esc(tip(v))}">${big ? `<b>${esc(v.cycle)}</b>` : ""}</span>`).join("")}</span>`;
}

PAGES["/software"] = async (el, token) => {
  const qp = new URLSearchParams(location.search);
  let filter = qp.get("filter") === "eol" ? "eol" : qp.get("filter") === "vulns" ? "problems" : "all", sw = qp.get("sw") || "", q = "";
  let data = await GET("/api/software");
  if (token !== pageToken) return;
  const problem = (e) => (e.eol && ["eol", "soon"].includes(e.eol.state)) || swFix(e) > 0 || e.security;
  const match = (e) => filter === "all" || (filter === "eol" ? e.eol && ["eol", "soon"].includes(e.eol.state) : problem(e));
  el.innerHTML = pageHead("Wichtige Pakete", "PHP, Datenbanken, Webserver, OpenSSL, OpenSSH, Kernel & Co. auf allen Clients – mit Version, Support-Ende und bekannten Sicherheitslücken.",
    `<button class="btn gray" type="button" data-refresh>${icon("refresh")} Jetzt abgleichen</button>`) +
    (data.online ? "" : callout("yellow", "Abgleich ausgeschaltet", "Sicherheitslücken und Support-Daten werden nicht abgefragt. Einschalten unter <a href=\"/settings\" data-go>Einstellungen</a>.")) +
    `<div class="swm"><nav class="swm-index" aria-label="Programme" data-index></nav><div class="swm-main">
      <div class="rp-bar"><div class="seg" role="group" aria-label="Filter"><button type="button" data-sf="all">Alle</button><button type="button" data-sf="problems">Mit Handlungsbedarf</button><button type="button" data-sf="eol">Support-Ende</button></div>
        <input type="search" placeholder="Client, Version oder Paket …" data-q style="max-width:260px" aria-label="Suchen"></div>
      <div data-detail></div><div data-list></div>
      <details class="swm-help"><summary>Wie wird der Support bewertet?</summary><p>Stammt ein Paket aus dem Archiv der Distribution, kommen die Sicherheitsfixes von der Distribution – es gilt als unterstützt, solange die Distributionsversion Support hat, auch wenn der Upstream-Support schon endete („Über Distribution“). Bei Paketen aus Fremdquellen (z. B. deb.sury.org, nginx.org, MySQL-Repository) zählt das Upstream-Support-Ende laut endoflife.date.</p></details></div></div>`;
  const draw = () => {
    const all = data.entries || [];
    const progs = new Map();
    for (const e of all) { if (!progs.has(e.id)) progs.set(e.id, { id: e.id, name: e.name, cat: e.category, items: [] }); progs.get(e.id).items.push(e); }
    if (sw && !progs.has(sw)) sw = "";
    for (const p of progs.values()) {
      p.vers = swVersions(p.items);
      p.mixed = new Set(p.items.map((e) => (e.source || "").replace(/[-\d.]+$/, ""))).size > 1; // different packages (docker-ce, docker.io), not just versions (php8.1, php8.2)
      p.bad = p.items.filter(problem).length;
      p.tone = p.items.some((e) => swSup(e) === "eol" || swFix(e) > 0) ? "bad" : p.bad || p.items.some((e) => e.upgrade || e.kept) ? "warn" : "ok";
    }
    // index
    const cats = new Map();
    for (const p of [...progs.values()].sort((a, b) => a.name.localeCompare(b.name, "de"))) { if (!cats.has(p.cat)) cats.set(p.cat, []); cats.get(p.cat).push(p); }
    const catOrder = [...cats.keys()].sort((a, b) => (SWCAT.indexOf(a) + 1 || 99) - (SWCAT.indexOf(b) + 1 || 99) || a.localeCompare(b, "de"));
    const range = (p) => { const cs = [...new Set(p.vers.map((v) => v.cycle))]; return cs.length > 1 ? `${cs[cs.length - 1]} – ${cs[0]}` : cs[0] || ""; };
    qs("[data-index]", el).innerHTML = !progs.size ? `<p class="muted small" style="margin:4px">Noch nichts erkannt.</p>` :
      catOrder.map((c) => `<div class="swx-cat" role="group" aria-label="${esc(c)}">${cats.get(c).map((p, i, list) =>
        `<div class="swx-cell${i === list.length - 1 ? " last" : ""}"><span class="swx-lab" aria-hidden="true">${i ? "" : `<span>${esc(c)}</span>`}</span><button type="button" class="swx-item ${sw === p.id ? "on" : ""} ${p.items.some(match) ? "" : "dim"}" data-sw="${esc(sw === p.id ? "" : p.id)}" aria-pressed="${sw === p.id}" title="${esc(`${p.name}: ${plural(p.items.length, "Client", "Clients")}${p.bad ? `, ${p.bad} mit Handlungsbedarf` : ""}`)}">
          <span class="swx-dot ${p.tone}" aria-hidden="true"></span><span class="swx-name">${esc(p.name)}</span><span class="swx-n ${p.bad ? p.tone : ""}">${p.bad || p.items.length}</span>
          <span class="swx-sub"><span class="swx-range">${esc(range(p))}</span>${verBar(p.vers)}</span></button></div>`).join("")}</div>`).join("");
    // a category that wraps names itself again at the start of the next row
    const idx = qs("[data-index]", el), on = qs(".swx-item.on", idx);
    const relabel = () => qsa(".swx-cat", idx).forEach((cat) => {
      let top = null;
      qsa(".swx-cell", cat).forEach((cell, i) => {
        const lab = qs(".swx-lab", cell), cont = i > 0 && cell.offsetTop !== top;
        if (i > 0) lab.innerHTML = cont ? `<span class="cont">${esc(cat.getAttribute("aria-label"))}</span>` : "";
        top = cell.offsetTop;
      });
    });
    relabel();
    if (!idx.ro) { idx.ro = new ResizeObserver(() => relabel()); idx.ro.observe(idx); }
    // narrow screens: the index is a horizontal strip – keep the chosen program visible in it
    if (on && idx.scrollWidth > idx.clientWidth) idx.scrollLeft = Math.max(0, on.offsetLeft - idx.offsetLeft - 8);
    qsa("[data-sf]", el).forEach((b) => b.setAttribute("aria-pressed", String(b.dataset.sf === filter)));
    // detail head of the chosen program
    const p = sw ? progs.get(sw) : null;
    qs("[data-detail]", el).innerHTML = !p ? "" : (() => {
      const eolN = p.items.filter((e) => swSup(e) === "eol").length, soonN = p.items.filter((e) => swSup(e) === "soon").length;
      const fixN = p.items.filter((e) => swFix(e) > 0).length, updN = p.items.filter((e) => e.upgrade).length, keptN = p.items.filter((e) => !e.upgrade && e.kept).length;
      const facts = [plural(p.items.length, "Client", "Clients"), eolN ? `<span class="bad">${eolN} ohne Support</span>` : "", soonN ? `<span class="warn-ink">${soonN} mit bald endendem Support</span>` : "",
        fixN ? `<span class="bad">${fixN} mit behebbaren hohen Lücken</span>` : "", updN ? `${updN} mit Update` : "", keptN ? `<span class="warn-ink">${keptN} mit zurückgehaltenem Update</span>` : ""].filter(Boolean).join(", ");
      return `<section class="panel swm-detail"><div class="swm-dh"><h2 class="panel-title">${esc(p.name)}</h2><span class="muted">${esc(p.cat)}</span><button type="button" class="btn ghost sm" data-sw="">${icon("x", "sm")} Alle Programme</button></div>
        <p class="swm-facts">${facts}</p>${verBar(p.vers, true)}
        <ul class="swm-vers">${p.vers.map((v) => `<li><span class="vdot s-${v.sup}"></span><b>${esc(v.cycle)}</b> ${plural(v.n, "Client", "Clients")} – ${SWSUP[v.sup][1]}${v.until ? (v.sup === "eol" ? ` seit ${esc(fmtDate(v.until))}` : ` bis ${esc(fmtDate(v.until))}`) : ""}</li>`).join("")}</ul></section>`;
    })();
    qsa("[data-index] [data-sw], [data-detail] [data-sw]", el).forEach((b) => b.onclick = () => { sw = b.dataset.sw; history.replaceState({}, "", sw ? `/software?sw=${enc(sw)}` : "/software"); draw(); });
    // installations, grouped by program
    const list = all.filter((e) => (!sw || e.id === sw) && match(e) &&
      (!q || [e.name, e.host, e.upstream, e.version, e.cycle, ...(e.packages || [])].join(" ").toLowerCase().includes(q)));
    const box = qs("[data-list]", el);
    if (!all.length) { box.innerHTML = `<div class="panel">${empty("Noch nichts erkannt", "Sobald Clients geprüft sind, erscheinen hier PHP, MySQL, Nginx, Apache & Co. mit Version, Support-Ende und Sicherheitslücken.", "", "box")}</div>`; return; }
    if (!list.length) { box.innerHTML = `<div class="panel">${empty(filter === "all" ? "Keine Treffer" : "Nichts zu tun", filter === "all" ? "Suche ändern." : "Für diese Auswahl gibt es keinen Handlungsbedarf.", "", filter === "all" ? "search" : "check")}</div>`; return; }
    const groups = new Map();
    for (const e of list) { if (!groups.has(e.id)) groups.set(e.id, []); groups.get(e.id).push(e); }
    const order = [...groups.keys()].sort((a, b) => progs.get(a).name.localeCompare(progs.get(b).name, "de"));
    const row = (e) => {
      const tone = swSup(e) === "eol" || swFix(e) ? "st-crit" : problem(e) || e.kept ? "st-warn" : "st-ok";
      const sup = e.eol && EOLS[e.eol.state] ? `${eolPill(e.eol)}${e.eol.eol ? ` <span class="t-sub inline">${e.eol.state === "eol" ? "seit" : "bis"} ${esc(fmtDate(e.eol.eol))}</span>` : ""}` : '<span class="muted">—</span>';
      return `<tr class="dt-row ${tone}" data-href="/hosts/${enc(e.host_id)}#software">
        <td data-l="Client"><a class="t-main" href="/hosts/${enc(e.host_id)}#${e.path || e.id === "aio" ? "apps" : "software"}" data-go>${esc(e.host)}</a> <span class="hl-os">${esc(osShort({ os: e.host_os }))}</span>${e.path ? `<div class="t-sub mono">${esc(e.path)}</div>` : ""}</td>
        <td data-l="Version" class="mono small" title="Paket: ${esc(e.version)}${(e.packages || []).length ? ` (${esc(e.packages.join(", "))})` : ""}">${esc(sw ? e.version || e.upstream : e.upstream || e.version)}${!sw && progs.get(e.id).mixed ? ` ${swPkgs([e])}` : ""}</td>
        <td data-l="Update" class="small">${swUpdate(e, e.kept, e.holds, (t, c) => ` <span class="t-sub inline ${c}">${esc(t)}</span>`)}</td>
        <td data-l="Support" class="nowrap">${sup}</td>
        <td data-l="Lücken">${e.id === "kernel" ? '<span class="muted small">über Kernel-Updates</span>' : e.category === "Web-Anwendung" ? '<span class="muted small" title="Für WordPress und Nextcloud fragt PK95 Patch keine Schwachstellen-Datenbank ab – maßgeblich sind Version und Support">—</span>' : vulnInfo(swVulns(e), e.assessed)}</td></tr>`;
    };
    // a chosen program: one block per version and package, newest first
    const blocks = (es) => {
      const m = new Map();
      for (const e of es) { const k = [e.upstream || e.version, e.source || "", e.vendor ? 1 : 0].join("\t"); if (!m.has(k)) m.set(k, []); m.get(k).push(e); }
      const ver = (b) => b[0].upstream || b[0].version;
      return [...m.values()].sort((a, b) => ver(b).localeCompare(ver(a), "de", { numeric: true })).map((b) => {
        const sup = b.map(swSup).sort((x, y) => SWSUP[y][0] - SWSUP[x][0])[0];
        return `<tbody><tr class="ver-row"><th colspan="5" scope="rowgroup"><div class="ver-h"><span class="vdot s-${sup}"></span><b>${esc(ver(b))}</b>${swPkgs(b)}<span class="ver-src">${esc(swOrigin(b))}</span><span class="ver-n">${plural(b.length, "Client", "Clients")}</span></div></th></tr>${b.map(row).join("")}</tbody>`;
      }).join("");
    };
    box.innerHTML = `<div class="panel flush"><div class="table-wrap"><table class="resp sw-table"><thead><tr><th>Client</th><th>Version</th><th>Update</th><th>Support</th><th>Lücken</th></tr></thead>
      ${order.map((id) => { const pp = progs.get(id), es = groups.get(id).sort((a, b) => b.cycle.localeCompare(a.cycle, "de", { numeric: true }) || a.host.localeCompare(b.host, "de", { numeric: true }));
        return sw ? blocks(es) : `<tbody><tr class="grp-row"><td colspan="5"><button type="button" class="grp-tog" data-sw="${esc(id)}"><span class="swx-dot ${pp.tone}"></span><b>${esc(pp.name)}</b><span class="grp-n">${es.length}</span>${verBar(pp.vers)}<span class="grp-note muted">${esc(pp.cat)}</span></button></td></tr>${es.map(row).join("")}</tbody>`; }).join("")}
      </table></div></div>`;
    qsa("[data-list] [data-sw]", el).forEach((b) => b.onclick = () => { sw = b.dataset.sw; history.replaceState({}, "", `/software?sw=${enc(sw)}`); draw(); scrollTo({ top: 0, behavior: "smooth" }); });
    bindRowLinks(box);
  };
  qsa("[data-sf]", el).forEach((b) => b.onclick = () => { filter = b.dataset.sf; draw(); });
  qs("[data-q]", el).oninput = (e) => { q = e.target.value.trim().toLowerCase(); draw(); };
  qs("[data-refresh]", el).onclick = (e) => run(e.currentTarget, async () => { await POST("/api/risk/refresh"); await new Promise((r) => setTimeout(r, 2500)); data = await GET("/api/software"); if (token === pageToken) draw(); }, "Abgleich gestartet – Ergebnisse erscheinen nach und nach.");
  draw();
  every(60000, token, async () => { data = await GET("/api/software"); if (token === pageToken) draw(); });
};

// ---------- vulnerabilities ----------
// fixedCell: the fixed version is per distribution; with several, list them per server.
function fixedCell(v) {
  const hs = v.hosts || [];
  const fixes = [...new Set(hs.map((h) => h.fixed).filter(Boolean))];
  const open = hs.filter((h) => !h.fixed).length;
  if (!fixes.length) return '<span class="muted">noch kein Fix</span>';
  const ready = hs.filter((h) => h.fixed && h.upgrade).length;
  const sub = `${ready ? `<div class="t-sub good">${ready} von ${hs.length} mit Update bereit</div>` : ""}${open ? `<div class="t-sub">${open}× noch kein Fix</div>` : ""}`;
  if (fixes.length === 1) return `<span class="mono">${esc(fixes[0])}</span>${sub}`;
  const tip = hs.map((h) => `${h.host}: ${h.fixed || "noch kein Fix"}`).join("\n");
  return `<span title="${esc(tip)}" style="text-decoration:underline dotted">je nach System (${fixes.length} Versionen)</span>${sub}`;
}

PAGES["/vulns"] = async (el, token) => {
  let sev = lsGet("pk95patch-vsev") || "high", fixOnly = lsGet("pk95patch-vfix") !== "0", q = "";
  let data = await GET("/api/vulns");
  if (!state.ov) await loadOverview().catch(() => {}); // tells which clients the lookup does not cover
  if (token !== pageToken) return;
  const draw = () => {
    const all = data.vulns || [];
    const n = (s) => all.filter((v) => v.severity === s && v.fixed).length;
    const noFix = all.filter((v) => !v.fixed && SRANK[v.severity] >= 4).length;
    const un = data.online ? ((state.ov || {}).hosts || []).filter(unassessed).map((h) => h.name) : [];
    const list = all.filter((v) => (sev === "all" || SRANK[v.severity] >= (sev === "critical" ? 5 : 4)) && (!fixOnly || v.fixed) &&
      (!q || [v.id, v.summary, v.software, ...(v.hosts || []).map((h) => h.host)].join(" ").toLowerCase().includes(q)));
    qs("[data-stats]", el).innerHTML = `${stat("Kritisch, behebbar", n("critical"), "ein Update schließt sie", n("critical") ? "rp-bad" : "rp-ok")}${stat("Hoch, behebbar", n("high"), "ein Update schließt sie", n("high") ? "rp-bad" : "rp-ok")}
      ${stat("Mittel / niedrig, behebbar", n("medium") + n("low"), `${n("unknown")} unbewertet`, "")}${stat("Kritisch/hoch ohne Fix", noFix, "Distribution hat noch keinen Fix", "")}`;
    qsa("[data-sev]", el).forEach((b) => b.setAttribute("aria-pressed", String(b.dataset.sev === sev)));
    qs("[data-list]", el).innerHTML = (un.length ? `<p class="muted small" style="margin:8px 16px">${plural(un.length, "Client", "Clients")} nicht (vollständig) abgeglichen, hier können Lücken fehlen: ${esc(nameList(un))}.</p>` : "") + (!all.length ? `<div class="panel">${empty(!data.online ? "Abgleich ausgeschaltet" : un.length ? "Noch keine Lücken bekannt" : "Keine bekannten Lücken", data.online ? "Für die wichtigen Pakete auf deinen Clients sind keine Sicherheitslücken bekannt – oder der Abgleich läuft noch." : "Einschalten unter Einstellungen.", "", "shield")}</div>` :
      !list.length ? `<div class="panel">${empty("Keine Treffer", "Filter ändern.", "", "search")}</div>` :
      `<div class="panel flush"><div class="table-wrap"><table class="resp vuln-table"><thead><tr><th>Schwere</th><th>Lücke</th><th>Software</th><th>Betroffene Clients</th><th>Behoben in</th></tr></thead><tbody>
      ${list.slice(0, 500).map((v) => `<tr><td data-l="Schwere">${sevPill(v.severity, v.score)}</td>
        <td data-l="Lücke"><a href="${esc(v.url)}" target="_blank" rel="noopener noreferrer" class="mono small">${esc(v.id)} ${icon("external", "sm")}</a><div class="small">${esc(v.summary || "")}</div></td>
        <td data-l="Software" class="small">${esc(v.software)}</td>
        <td data-l="Betroffene Clients" class="small">${(v.hosts || []).map((h) => `<a href="/hosts/${enc(h.host_id)}#vulns" data-go class="host-chip ${h.upgrade && h.fixed ? "fixable" : ""}" title="${esc(h.package)} ${esc(h.version)}${h.fixed ? ` · behoben in ${esc(h.fixed)}` : ""}${h.upgrade ? " · Update verfügbar" : ""}">${esc(h.host)}</a>`).join(" ")}</td>
        <td data-l="Behoben in" class="small">${fixedCell(v)}</td></tr>`).join("")}
      </tbody></table></div></div><p class="muted small" style="margin:8px 16px">${list.length > 500 ? `Die ersten 500 von ${list.length}. ` : ""}Quelle: OSV.dev (Debian Security Tracker, Ubuntu CVE Tracker, Rocky/Alma-Advisories), Schwere nach CVSS v3, sonst v4. Clients mit grünem Rand haben das behebende Update bereits zur Installation bereit.</p>`);
  };
  el.innerHTML = pageHead("Sicherheitslücken", "Bekannte Schwachstellen (CVE) in den wichtigen Paketen aller Clients – eindeutig gezählt, schlimmste zuerst.",
    `<button class="btn gray" type="button" data-refresh>${icon("refresh")} Jetzt abgleichen</button>`) +
    `<div class="rp-stats" data-stats></div><div class="rp-bar"><div class="seg" role="group" aria-label="Schwere">
      <button type="button" data-sev="critical">Kritisch</button><button type="button" data-sev="high">Kritisch & hoch</button><button type="button" data-sev="all">Alle</button></div>
      <label class="check inline-check"><input type="checkbox" data-fix ${fixOnly ? "checked" : ""}> <span>nur per Update behebbare</span></label>
      <input type="search" placeholder="CVE, Software, Client …" data-q style="max-width:260px" aria-label="Suchen"></div><div data-list></div>`;
  qsa("[data-sev]", el).forEach((b) => b.onclick = () => { sev = b.dataset.sev; lsSet("pk95patch-vsev", sev); draw(); });
  qs("[data-fix]", el).onchange = (e) => { fixOnly = e.target.checked; lsSet("pk95patch-vfix", fixOnly ? "1" : "0"); draw(); };
  qs("[data-q]", el).oninput = (e) => { q = e.target.value.trim().toLowerCase(); draw(); };
  qs("[data-refresh]", el).onclick = (e) => run(e.currentTarget, async () => { await POST("/api/risk/refresh"); await new Promise((r) => setTimeout(r, 2500)); data = await GET("/api/vulns"); if (token === pageToken) draw(); }, "Abgleich gestartet.");
  draw();
  every(60000, token, async () => { data = await GET("/api/vulns"); if (token === pageToken) draw(); });
};

// ---------- package search ----------
PAGES["/packages"] = async (el, token) => {
  let q = new URLSearchParams(location.search).get("q") || "", timer = null;
  el.innerHTML = pageHead("Paketsuche", "Welche Clients haben ein bestimmtes Paket installiert – und in welcher Version? Zum Beispiel xz-utils, log4j, openssl oder php.") +
    `<div class="rp-bar"><input type="search" placeholder="Paketname (mindestens 2 Zeichen) …" data-q value="${esc(q)}" style="max-width:420px" aria-label="Paket suchen" autofocus></div><div data-list></div>`;
  let seq = 0;
  const search = async () => {
    const box = qs("[data-list]", el);
    if (q.length < 2) { box.innerHTML = `<div class="panel">${empty("Paket suchen", "Gib mindestens zwei Zeichen ein.", "", "search")}</div>`; return; }
    const mine = ++seq;
    let r;
    try { r = await GET(`/api/packages?q=${enc(q)}`); } catch (e) { if (mine === seq) toastErr(e); return; }
    if (token !== pageToken || mine !== seq) return; // a newer search is on its way
    const hits = r.hits || [];
    const hostsN = new Set(hits.map((h) => h.host_id)).size;
    box.innerHTML = !hits.length ? `<div class="panel">${empty("Nicht gefunden", `Kein installiertes Paket enthält „${esc(q)}“.`, "", "search")}</div>` :
      `<div class="panel flush"><div class="panel-head"><div class="panel-title">${plural(hits.length, "Treffer", "Treffer")} auf ${plural(hostsN, "Client", "Clients")}</div></div><div class="table-wrap"><table class="resp"><thead><tr><th>Paket</th><th>Client</th><th>Version</th><th>Update</th></tr></thead><tbody>
      ${hits.map((h) => `<tr class="dt-row" data-href="/hosts/${enc(h.host_id)}#packages"><td data-l="Paket" class="mono small"><b>${esc(h.name)}</b></td><td data-l="Client"><a href="/hosts/${enc(h.host_id)}" data-go>${esc(h.host)}</a></td>
        <td data-l="Version" class="mono small">${esc(h.version)}</td><td data-l="Update" class="mono small">${h.upgrade ? `${esc(h.upgrade)} ${h.security ? pill("Sicherheit", "amber") : ""}` : '<span class="muted">—</span>'}</td></tr>`).join("")}
      </tbody></table></div>${r.more ? '<p class="muted small" style="margin:8px 16px">Nur die ersten 500 Treffer – Suche eingrenzen.</p>' : ""}</div>`;
    bindRowLinks(box);
  };
  const inp = qs("[data-q]", el);
  inp.oninput = () => {
    q = inp.value.trim(); clearTimeout(timer);
    timer = setTimeout(() => { if (token !== pageToken) return; history.replaceState({}, "", q ? `/packages?q=${enc(q)}` : "/packages"); search(); }, 250);
  };
  inp.focus();
  await search();
};

// ---------- jobs ----------
PAGES["/jobs"] = async (el, token) => {
  const qp = new URLSearchParams(location.search);
  let st = ["active", "failed", "changes"].includes(qp.get("state")) ? qp.get("state") : "", list = [], more = false;
  const load = async (append) => {
    const before = append && list.length ? list[list.length - 1].id : 0;
    const p = st === "changes" ? "kind=changes" : `state=${enc(st)}`;
    const r = await GET(`/api/jobs?${p}&before=${before}`);
    if (token !== pageToken) return;
    list = append ? list.concat(r.jobs || []) : r.jobs || [];
    more = !!r.more;
    qsa("[data-st]", el).forEach((b) => b.setAttribute("aria-pressed", String(b.dataset.st === st)));
    const box = qs("[data-list]", el);
    keepFocus(box, () => { box.innerHTML = !list.length ? `<div class="panel">${empty("Keine Aufträge", st === "active" ? "Gerade läuft nichts." : "", "", "list")}</div>` :
      `<div class="panel flush"><div class="table-wrap"><table class="resp"><thead><tr><th>Zustand</th><th>Auftrag</th><th>Client</th><th>Auslöser</th><th>Zeit</th><th>Dauer</th></tr></thead><tbody>
      ${list.map((j) => `<tr class="dt-row" data-job="${int(j.id)}" style="cursor:pointer"><td data-l="Zustand">${jobPill(j.state)}</td>
        <td data-l="Auftrag">${icon(KIND_IC[j.kind] || "list", "sm")} <button class="t-main row-main" type="button" data-job="${int(j.id)}">${esc(KIND[j.kind] || j.kind)}</button><div class="t-sub">${esc(j.summary || "")}</div></td>
        <td data-l="Client"><a href="/hosts/${enc(j.host_id)}#jobs" data-go>${esc(j.host_name)}</a></td>
        <td data-l="Auslöser" class="small">${esc(j.trigger || "")}</td>
        <td data-l="Zeit" class="small nowrap" title="${esc(fmtTime(j.created, true))}">${esc(fmtTime(j.started || j.created, true))}</td>
        <td data-l="Dauer" class="small nowrap">${j.state === "running" ? '<span class="spinner sm"></span>' : esc(fmtDur(j.started, j.ended) || "—")}</td></tr>`).join("")}
      </tbody></table></div></div>${more ? `<div style="text-align:center;margin:12px"><button class="btn gray" type="button" data-more>Ältere laden</button></div>` : ""}`; });
    bindJobs(box, () => load(false));
    const m = qs("[data-more]", box);
    if (m) m.onclick = () => run(m, () => load(true));
  };
  el.innerHTML = pageHead("Aufträge", "Prüfungen, Installationen und Neustarts – von Hand, nach Zeitplan oder durch eine Richtlinie. Klick zeigt das Protokoll.",
    `<button class="btn gray" type="button" data-report>${icon("download")} Patch-Bericht (PDF)</button>`) +
    `<div class="rp-bar"><div class="seg" role="group" aria-label="Filter">${[["", "Alle"], ["active", "Laufend"], ["changes", "Installationen & Neustarts"], ["failed", "Fehlgeschlagen"]].map(([k, l]) => `<button type="button" data-st="${k}">${l}</button>`).join("")}</div></div><div data-list>${loadingPanel()}</div>`;
  qsa("[data-st]", el).forEach((b) => b.onclick = () => { st = b.dataset.st; history.replaceState({}, "", st ? `/jobs?state=${st}` : "/jobs"); load(false); });
  qs("[data-report]", el).onclick = () => reportDialog();
  await load(false);
  every(() => (list.some((j) => j.state === "running" || j.state === "queued") ? 3000 : 20000), token, () => (list.length <= 50 ? load(false) : null));
};

// ---------- events ----------
PAGES["/events"] = async (el, token) => {
  let sev = "", list = [], more = false;
  const load = async (append) => {
    const before = append && list.length ? list[list.length - 1].id : 0;
    const r = await GET(`/api/events?severity=${enc(sev)}&before=${before}`);
    if (token !== pageToken) return;
    list = append ? list.concat(r.events || []) : r.events || [];
    more = !!r.more;
    qs("[data-list]", el).innerHTML = list.length ? `<div class="panel flush"><div class="rows">${list.map(eventRow).join("")}</div></div>${more ? `<div style="text-align:center;margin:12px"><button class="btn gray" type="button" data-more>Ältere laden</button></div>` : ""}` : empty("Keine Ereignisse", "", "", "bell");
    const m = qs("[data-more]", el);
    if (m) m.onclick = () => run(m, () => load(true));
  };
  el.innerHTML = pageHead("Ereignisse", "Was PK95 Patch beobachtet und getan hat: neue Sicherheitsupdates, Installationen, Neustarts, Fehler und neue Clients.",
    `<select data-sev aria-label="Schweregrad" style="width:auto"><option value="">Alle Stufen</option><option value="warning">ab Warnung</option><option value="critical">nur Kritisch</option></select>`) + `<div data-list>${loadingPanel()}</div>`;
  qs("[data-sev]", el).onchange = (e) => { sev = e.target.value; load(false); };
  await load(false);
  every(30000, token, () => (list.length <= 50 ? load(false) : null));
};

// ---------- policies (groups) ----------
function groupDialog(g, hosts, done, groups = []) {
  const isNew = !g || !g.id;
  g = g || { mode: "security", days: [], start: "03:00", duration: 120, reboot: "never", exclude: [], delay: 0 };
  const members = new Set(hosts.filter((h) => h.group_id === g.id).map((h) => h.id));
  // own windows of the container and the application updates ("docker_…", "apps_…")
  const laneDays = (k, label) => { const ds = g[`${k}_days`] || []; return `<div class="field wide" data-field="${k}_days"><span class="fl">${label}</span><div class="day-boxes">${DAY_ORDER.map((d) => `<label class="day-box"><input type="checkbox" data-lday="${k}" value="${d}" ${!ds.length || ds.includes(d) ? "checked" : ""}><span>${DAYS[d]}</span></label>`).join("")}</div><span class="err" hidden></span></div>`; };
  const laneFields = (k, what) => [
    { name: `${k}_own`, label: `Wann (${what})`, type: "select", wide: true, value: g[k] && !g[`${k}_own`] ? "" : "own", options: [["own", "Eigenes Zeitfenster – unabhängig von den Paket-Updates"], ["", "Im Wartungsfenster der Pakete, nach den Updates"]] },
    { name: `html_${k}days`, type: "html", wide: true, html: laneDays(k, `Wochentage (${what})`) },
    { name: `${k}_start`, label: "Beginn", type: "time", value: g[`${k}_start`] || (k === "apps" ? "05:00" : "04:00") },
    { name: `${k}_duration`, label: "Dauer (Minuten)", type: "number", value: g[`${k}_duration`] || 60, min: 15, max: 720, hint: "Gilt auch bei „Nur melden“ für die Pakete." },
  ];
  const dayBoxes = `<div class="field wide" data-field="days"><span class="fl">Wochentage</span><div class="day-boxes">${DAY_ORDER.map((d) => `<label class="day-box"><input type="checkbox" data-day="${d}" ${!g.days.length || g.days.includes(d) ? "checked" : ""}><span>${DAYS[d]}</span></label>`).join("")}</div><span class="hint">Alle angehakt = täglich.</span><span class="err" hidden></span></div>`;
  const hostBoxes = hosts.length ? `<div class="field wide"><span class="fl">Clients in dieser Richtlinie</span><div class="host-boxes">${[...hosts].sort(byName).map((h) => `<label class="check"><input type="checkbox" data-member="${esc(h.id)}" ${members.has(h.id) ? "checked" : ""}><span class="ct"><span>${esc(h.name)}</span><small>${h.group_id === g.id ? "" : "jetzt: " + esc(h.group_name)}</small></span></label>`).join("")}</div>
    <span class="hint">${g.id === "default" ? "Clients verlassen die Standard-Richtlinie, indem du sie einer anderen Richtlinie zuordnest." : "Abgewählte Clients kommen in die Standard-Richtlinie."}</span></div>` : "";
  formDialog({
    title: isNew ? "Update-Richtlinie anlegen" : `Richtlinie „${g.name}“ bearbeiten`, ic: "calendar",
    text: "Im Wartungsfenster aktualisiert PK95 Patch zuerst die Paketlisten und installiert dann die passenden Updates – pro Fenster einmal.",
    fields: [
      { name: "name", label: "Name", value: g.name || "", required: true, placeholder: "z. B. Webserver" },
      { name: "html_ksec", type: "html", wide: true, html: `<div class="form-sec"><b>Pakete</b><span>Was im Wartungsfenster installiert wird und was danach passiert.</span></div>` },
      { name: "mode", type: "radio", label: "Automatisch installieren", value: g.mode, options: [["off", "Nur melden", "Nichts automatisch installieren"], ["security", "Sicherheitsupdates", "Nur Updates aus den Security-Quellen"], ["all", "Alle Updates", "Auch Fehlerbehebungen und neue Versionen"]] },
      { name: "html_days", type: "html", wide: true, html: dayBoxes },
      { name: "start", label: "Beginn", type: "time", value: g.start },
      { name: "duration", label: "Dauer (Minuten)", type: "number", value: g.duration, min: 15, max: 720, hint: "Nur in diesem Zeitraum werden Installationen gestartet." },
      { name: "reboot", label: "Neustart", type: "select", value: g.reboot, options: [["never", "Nie automatisch"], ["needed", "Wenn erforderlich, im Wartungsfenster"]] },
      { name: "reboot_pve", type: "checkbox", wide: true, label: "Auch Proxmox-Server (VE und Backup Server) automatisch neu starten", value: !!g.reboot_pve,
        hint: "Proxmox VE: nur ohne laufende VMs, Container und Aufgaben, mit Quorum und höchstens ein Knoten pro Cluster; Ceph-Knoten nie. Backup Server: nur wenn keine Sicherung, kein Verify, Sync oder Garbage Collection läuft. Direkt vor dem Neustart prüft der Client das noch einmal selbst." },
      { name: "full_upgrade", label: "Zurückgehaltene Pakete", type: "select", wide: true, value: g.full_upgrade || "", options: [["", "Nicht automatisch – nur von Hand (Full-Upgrade auf der Client-Seite)"], ["safe", "Automatisch, wenn dabei nichts entfernt wird"], ["remove", "Automatisch, auch mit Entfernungen laut Vorschau (höchstens 10)"]],
        hint: "Pakete, die apt zurückhält, weil sie neue Abhängigkeiten oder eine Paketentfernung brauchen (z. B. jellyfin-ffmpeg7 → 8). Nur bei „Alle Updates“ ohne Zurückhalten, nicht auf Proxmox-Knoten. Entfernt wird nur, was die letzte Prüfung als Vorschau zeigte – sonst installiert der Lauf den Rest ohne Entfernungen." },
      { name: "winget", label: "Windows: Programme über winget", type: "select", wide: true, value: g.winget || "", options: [["", "Mit „Alle Updates“ installieren"], ["always", "Auch bei „Sicherheitsupdates“ installieren"], ["never", "Nie automatisch"]],
        hint: "Chrome, Firefox, 7-Zip & Co. – einzelne Programme lassen sich unter „Nie automatisch installieren“ ausnehmen, z. B. winget:Mozilla.Firefox." },
      { name: "drivers", type: "checkbox", wide: true, label: "Windows: Treiber mitinstallieren (nur bei „Alle Updates“)", value: !!g.drivers, hint: "Sonst nur von Hand über die Auswahl in der Update-Liste. Feature-Upgrades (neue Windows-Version) installiert keine Richtlinie – dafür gibt es auf der PC-Seite das geprüfte Upgrade." },
      { name: "restart_services", type: "checkbox", wide: true, label: "Nach den Updates betroffene Dienste neu starten", value: !!g.restart_services,
        hint: "Dienste, die noch alte Bibliotheken nutzen (z. B. nginx und PHP-FPM nach einem OpenSSL-Update), laufen sonst mit dem alten, unsicheren Code weiter. Geschützt und nie neu gestartet: dbus, Anmeldung, Netzwerk, Docker/containerd, Proxmox-Cluster, der Agent." },
      { name: "html_dsec", type: "html", wide: true, html: `<div class="form-sec"><b>Container</b><span>Docker-Compose-Dienste mit neuem Image – am besten in einem eigenen Zeitfenster.</span></div>` },
      { name: "docker", label: "Container automatisch aktualisieren", type: "select", wide: true, value: g.docker || "", options: [["", "Nein – nur von Hand (Container)"], ["update", "Ja – Compose-Dienste mit neuem Image aktualisieren"]],
        hint: "docker compose pull + up -d für jeden Dienst, dessen Image-Tag ein neueres Image hat. Ausnehmen unter „Nie automatisch installieren“ mit docker:projekt/dienst oder docker:image (z. B. docker:postgres*). Verzögerung und Rollout-Ringe gelten nur für Pakete." },
      ...laneFields("docker", "Container"),
      { name: "html_asec", type: "html", wide: true, html: `<div class="form-sec"><b>Web-Anwendungen</b><span>WordPress, Nextcloud und Nextcloud AIO – getrennt von Paketen und Containern, mit eigenem Zeitplan.</span></div>` },
      { name: "apps", label: "Web-Anwendungen automatisch aktualisieren", type: "select", wide: true, value: g.apps || "", options: [["", "Nein – nur von Hand"], ["core", "Ja – WordPress, Nextcloud und Nextcloud AIO selbst"], ["all", "Ja – auch Plugins, Themes und Nextcloud-Apps"]],
        hint: "WordPress: vorher Datenbank-Sicherung; Nextcloud AIO: mit seiner Sicherung, wenn eingerichtet. Ausnehmen mit app:wordpress, app:nextcloud, app:aio oder app:wordpress:/var/www/pfad." },
      ...laneFields("apps", "Anwendungen"),
      { name: "html_psec", type: "html", wide: true, html: `<div class="form-sec"><b>Regeln</b><span>Zurückhalten, Rollout-Ringe und Ausnahmen.</span></div>` },
      { name: "delay", label: "Updates zurückhalten (Tage)", type: "number", value: g.delay || 0, min: 0, max: 60, hint: "0 = sofort. Sonst nur Updates, die seit so vielen Tagen bekannt sind." },
      { name: "after", label: "Rollout: kommt nach Richtlinie", type: "select", value: g.after || "", options: [["", "– keine, sofort –"], ...groups.filter((x) => x.id !== g.id).map((x) => [x.id, x.name])],
        hint: "Rollout-Ring: ein Update erst installieren, wenn genau diese Version auf den Clients der gewählten Richtlinie erfolgreich lief. Schlägt dort eine Installation fehl, wartet dieser Ring." },
      { name: "after_days", label: "… und frühestens nach (Tagen)", type: "number", value: g.after_days || 3, min: 1, max: 60, hint: "Pakete, die es dort nicht gibt, warten so viele Tage, nachdem sie erschienen sind." },
      { name: "exclude", label: "Nie automatisch installieren", type: "textarea", value: (g.exclude || []).join("\n"), mono: true, wide: true, rows: 3, placeholder: "mysql-*\nlinux-image-*", hint: "Ein Paketname oder Muster mit * pro Zeile. Gilt auch für „Sicherheitsupdates installieren“ von Hand." },
      { name: "notes", label: "Notizen", type: "textarea", value: g.notes || "", wide: true, rows: 2 },
      ...(hostBoxes ? [{ name: "html_hosts", type: "html", wide: true, html: hostBoxes }] : []),
    ],
    onMount: (dlg) => {
      const sel = (n) => qs(`[name="${n}"]`, dlg), box = (n) => qs(`[data-field="${n}"]`, dlg);
      const sync = () => ["docker", "apps"].forEach((k) => {
        const on = !!sel(k).value, own = on && sel(`${k}_own`).value === "own";
        box(`${k}_own`).hidden = !on;
        [`html_${k}days`, `${k}_start`, `${k}_duration`].forEach((n) => { if (box(n)) box(n).hidden = !own; });
      });
      ["docker", "apps", "docker_own", "apps_own"].forEach((n) => sel(n).addEventListener("change", sync)); sync();
    },
    submit: async (v, dlg) => {
      const days = qsa("[data-day]", dlg).filter((c) => c.checked).map((c) => Number(c.dataset.day));
      if (!days.length) throw Object.assign(new Error("Bitte mindestens einen Wochentag wählen."), { fields: { days: "Mindestens ein Tag." } });
      const lanes = {};
      for (const [k, what] of [["docker", "Container"], ["apps", "Anwendungen"]]) {
        const own = !!v[k] && v[`${k}_own`] === "own";
        const ds = qsa(`[data-lday="${k}"]`, dlg).filter((c) => c.checked).map((c) => Number(c.value));
        if (own && !ds.length) throw Object.assign(new Error(`Bitte mindestens einen Wochentag für die ${what} wählen.`), { fields: { [`${k}_days`]: "Mindestens ein Tag." } });
        Object.assign(lanes, { [`${k}_own`]: own, [`${k}_days`]: own && ds.length < 7 ? ds : [], [`${k}_start`]: own ? v[`${k}_start`] : "", [`${k}_duration`]: own ? Number(v[`${k}_duration`]) : 0 });
      }
      const body = { ...g, name: v.name, mode: v.mode, days: days.length === 7 ? [] : days, start: v.start, duration: Number(v.duration), reboot: v.reboot, reboot_pve: !!v.reboot_pve, restart_services: !!v.restart_services, full_upgrade: v.full_upgrade || "", docker: v.docker || "", apps: v.apps || "", ...lanes, winget: v.winget || "", drivers: !!v.drivers, delay: Number(v.delay), after: v.after || "", after_days: v.after ? Number(v.after_days) || 3 : 0, exclude: String(v.exclude).split(/[\s,]+/).filter(Boolean), notes: v.notes };
      const saved = isNew ? await POST("/api/groups", body) : await PUT(`/api/groups/${enc(g.id)}`, body);
      if (hostBoxes) {
        const chosen = qsa("[data-member]", dlg).filter((c) => c.checked).map((c) => c.dataset.member);
        const removed = [...members].filter((id) => !chosen.includes(id));
        if (chosen.length) await POST("/api/hosts/group", { ids: chosen, group_id: saved.id });
        if (removed.length && saved.id !== "default") await POST("/api/hosts/group", { ids: removed, group_id: "default" });
      }
      toast("Richtlinie gespeichert.");
      if (done) done();
    },
  });
}

// polLane: one schedule lane of a policy – weekdays, the window on a 24-hour bar, the text.
// w: { days, start, duration } or null (no window); kind: "fill" / "fill green" / "ring".
function polLane(label, w, kind, text) {
  let segs = "", days = "";
  if (w && w.start) {
    const [hh, mm] = String(w.start).split(":").map(Number), from = hh * 60 + mm, to = from + Number(w.duration || 0);
    const seg = (a, b) => `<span class="pol-win ${kind}" style="left:${(a / 14.4).toFixed(2)}%;width:${(Math.max(b - a, 6) / 14.4).toFixed(2)}%"></span>`;
    segs = seg(from, Math.min(to, 1440)) + (to > 1440 ? seg(0, to - 1440) : "");
  }
  const on = (d) => w && (!w.days || !w.days.length || w.days.includes(d));
  days = DAY_ORDER.map((d) => `<span class="${on(d) ? "on" : ""}">${DAYS[d]}</span>`).join("");
  const now = new Date(), pos = ((now.getHours() * 60 + now.getMinutes()) / 14.4).toFixed(2);
  return `<div class="pol-lane${w ? "" : " none"}"><span class="pol-lname">${label}</span><span class="pol-days" aria-label="Wochentage">${days}</span>
    <span class="pol-bar" aria-hidden="true">${segs}<span class="pol-now" style="left:${pos}%"></span></span><span class="pol-text">${text}</span></div>`;
}
function polScale() {
  return `<div class="pol-lane pol-scale" aria-hidden="true"><span></span><span></span><span class="pol-bar">${[0, 6, 12, 18, 24].map((h) => `<i style="left:${(h / 24) * 100}%">${h}</i>`).join("")}</span><span></span></div>`;
}

PAGES["/policies"] = async (el, token) => {
  const draw = async () => {
    const r = await GET("/api/groups");
    if (token !== pageToken) return;
    const hosts = r.hosts || [];
    el.innerHTML = pageHead("Update-Richtlinien", "Jeder Client gehört zu genau einer Richtlinie. Sie legt fest, ob und wann Updates automatisch installiert werden und ob der Client danach neu starten darf.",
      `<button class="btn" type="button" data-new>${icon("plus")} Richtlinie anlegen</button>`) +
      `<div class="policy-list">${(r.groups || []).map((g) => {
        const members = hosts.filter((h) => h.group_id === g.id).sort(byName);
        const groupName = (id) => esc(((r.groups || []).find((x) => x.id === id) || {}).name || "?");
        const pkgLane = g.mode === "off" ? polLane("Pakete", null, "", "Nur melden – kein Wartungsfenster")
          : polLane("Pakete", g, g.mode === "all" ? "fill green" : "fill", `${esc(windowText(g))}${g.next ? `<span class="pol-next">nächstes ${esc(fmtNext(g.next))}</span>` : ""}`);
        const sideLane = (k, label) => {
          const w = { days: g[`${k}_days`] || [], start: g[`${k}_start`], duration: g[`${k}_duration`] };
          return !g[k] ? polLane(label, null, "", "Nur von Hand")
            : g[`${k}_own`] ? polLane(label, w, "ring", `${esc(windowText(w))}${g[`${k}_next`] ? `<span class="pol-next">nächstes ${esc(fmtNext(g[`${k}_next`]))}</span>` : ""}`)
            : polLane(label, g, "ring", "Im Paket-Fenster, nach den Updates");
        };
        const dockerLane = sideLane("docker", "Docker") + sideLane("apps", "Anwendungen");
        const facts = [
          ["Neustart", g.reboot === "needed" ? `wenn erforderlich${g.reboot_pve ? ", auch Proxmox einzeln" : ""}` : "nie automatisch"],
          ["Dienste", g.restart_services ? "betroffene neu starten" : "nicht neu starten"],
          g.mode === "all" && !g.delay && g.full_upgrade ? ["Zurückgehaltene Pakete", g.full_upgrade === "remove" ? "automatisch, auch mit Entfernungen" : "automatisch ohne Entfernungen"] : null,
          g.apps ? ["Anwendungen", g.apps === "all" ? "WordPress, Nextcloud mit Plugins, Themes und Apps" : "WordPress, Nextcloud und AIO selbst"] : null,
          g.delay ? ["Zurückhalten", plural(g.delay, "Tag", "Tage")] : null,
          g.after ? ["Rollout nach", `${groupName(g.after)}, ${plural(g.after_days, "Tag", "Tage")}`] : null,
          g.winget || g.drivers ? ["Windows", `winget ${({ "": "mit Alle Updates", always: "auch bei Sicherheitsupdates", never: "nie" })[g.winget || ""]}${g.drivers ? ", Treiber" : ""}`] : null,
          (g.exclude || []).length ? ["Ausgeschlossen", g.exclude.map((x) => `<code>${esc(x)}</code>`).join(" ")] : null,
        ].filter(Boolean);
        return `<section class="panel policy" aria-labelledby="pol-${esc(g.id)}">
          <header class="pol-head">
            <div class="pol-id"><h2 class="panel-title" id="pol-${esc(g.id)}">${esc(g.name)}</h2>${modePill(g.mode)}${g.builtin ? '<span class="tag">Standard</span>' : ""}</div>
            <div class="actions"><button class="btn gray sm" type="button" data-edit="${esc(g.id)}">${icon("pencil")} Bearbeiten</button>${g.builtin ? "" : `<button class="btn gray sm" type="button" data-del="${esc(g.id)}" title="Löschen" aria-label="Richtlinie ${esc(g.name)} löschen">${icon("trash")}</button>`}</div>
            <div class="pol-hosts"><span class="pol-count">${plural(members.length, "Client", "Clients")}</span>${members.map((h) => `<a href="/hosts/${enc(h.id)}" data-go class="host-chip">${esc(h.name)}</a>`).join("")}</div>
          </header>
          <div class="pol-lanes">${polScale()}${pkgLane}${dockerLane}</div>
          <dl class="pol-facts">${facts.map(([k, v]) => `<div><dt>${k}</dt><dd>${v}</dd></div>`).join("")}</dl>
          ${g.notes ? `<p class="pol-notes">${esc(g.notes)}</p>` : ""}</section>`;
      }).join("")}</div>`;
    qs("[data-new]", el).onclick = () => groupDialog(null, hosts, draw, r.groups || []);
    qsa("[data-edit]", el).forEach((b) => b.onclick = () => groupDialog((r.groups || []).find((g) => g.id === b.dataset.edit), hosts, draw, r.groups || []));
    qsa("[data-del]", el).forEach((b) => b.onclick = async () => {
      const g = (r.groups || []).find((x) => x.id === b.dataset.del);
      if (await confirmDialog({ title: `Richtlinie „${g.name}“ löschen?`, text: "Ihre Clients kommen in die Standard-Richtlinie." }))
        run(b, async () => { await DEL(`/api/groups/${enc(g.id)}`); await draw(); }, "Gelöscht.");
    });
  };
  el.innerHTML = pageHead("Update-Richtlinien", "Lade …");
  await draw();
};

// ---------- agents & SSH ----------
const ARCH_LABELS = { amd64: "x86-64 (amd64)", arm64: "ARM64" };
PAGES["/agents"] = async (el, token) => {
  const draw = async () => {
    const r = await GET("/api/agents");
    if (token !== pageToken) return;
    autoUpd = !!r.auto_update;
    const bins = r.binaries || [], agents = r.agents || [];
    const keyCmd = `mkdir -p ~/.ssh && chmod 700 ~/.ssh && echo '${r.public_key}' >> ~/.ssh/authorized_keys && chmod 600 ~/.ssh/authorized_keys`;
    el.innerHTML = pageHead("Agents & SSH", "Zwei Wege, einen Client anzubinden: der Agent meldet sich selbst per HTTPS (auch hinter Firewall und NAT), oder PK95 Patch verbindet sich per SSH.") +
      `<div class="grid">
        <div class="panel"><div class="panel-head"><div class="panel-title">Mit Agent</div>${pill("empfohlen", "green")}</div>
          <ol class="steps"><li><span>Befehl als <b>root</b> auf dem Client ausführen (Debian, Ubuntu, Proxmox, Rocky, Alma, RHEL, Fedora – mit systemd).</span></li>
          <li><span>Das Skript lädt den Agent von hier, prüft die SHA-256-Prüfsumme, meldet ihn an und richtet den Dienst <code>pk95patch-agent</code> ein.</span></li>
          <li><span>Der Client erscheint sofort in der Liste, die erste Prüfung läuft. Der Agent führt nur seine eingebauten Skripte aus – nie fremden Code vom Server.</span></li></ol>
          <div style="margin-top:16px">${state.locked ? callout("", "In der Demo nicht möglich", "Hier steht sonst der fertige Befehl mit Serveradresse und Anmeldeschlüssel zum Kopieren.") : r.command ? codeBlock(r.command) : r.insecure_url ? callout("yellow", "HTTPS-Adresse fehlt", `Agents verbinden sich nur über HTTPS. Unter <a href="/settings" data-go>Einstellungen</a> die https://-Adresse dieses Servers eintragen.`) : callout("yellow", "Agent-Dateien fehlen", "Im Docker-Image liegen sie unter /opt/pk95patch/agents. Ohne Image: <code>make agents</code>.")}</div>
          ${r.command_windows ? `<p class="small" style="margin:18px 0 6px"><b>Windows-PCs und -Server</b> (Windows 10/11, Server 2016 und neuer): in einer <b>PowerShell als Administrator</b> ausführen. Der Agent läuft danach als Dienst; Windows Update lädt nur noch herunter, installiert wird über PK95 Patch.</p>${codeBlock(r.command_windows)}` : ""}</div>
        <div class="panel"><div class="panel-head"><div class="panel-title">Per SSH</div>${pill("ohne Installation", "")}</div>
          <p class="panel-intro">Öffentlichen Schlüssel von PK95 Patch beim Benutzer root (oder einem Benutzer mit sudo ohne Passwort) hinterlegen, dann unter <a href="/hosts" data-go>Clients</a> „Per SSH hinzufügen“.</p>
          ${state.locked ? callout("", "In der Demo nicht möglich", "Hier steht sonst der Befehl, der den öffentlichen Schlüssel auf dem Client hinterlegt.") : `${codeBlock(keyCmd)}<p class="muted small" style="margin:8px 0 0">Fingerabdruck des Schlüssels: <span class="mono">${esc(r.key_fingerprint)}</span>. Den Host-Schlüssel jedes Clients merkt sich PK95 Patch beim ersten Kontakt.</p>`}
          <div style="margin-top:12px"><button class="btn gray sm" type="button" data-add>${icon("plus")} Client per SSH hinzufügen</button></div></div>
      </div>
      <div class="grid">
        <div class="panel"><div class="panel-head"><div class="panel-title">Anmeldung</div><div class="actions"><button class="btn gray sm" type="button" data-rotate>${icon("key")} Neu erzeugen</button></div></div>
          <table class="kv">
            <tr><td>Anmeldeschlüssel</td><td>${state.locked ? "in der Demo nicht sichtbar" : `<div class="code"><pre>${esc(r.enroll_key || "—")}</pre><button class="ib" type="button" title="Kopieren" aria-label="Anmeldeschlüssel kopieren" data-copy="${esc(r.enroll_key || "")}">${icon("copy")}</button></div>`}<div class="t-sub">Nur für die Installation. Jeder Agent bekommt danach eigene Zugangsdaten.</div></td></tr>
            <tr><td>Server-Adresse</td><td class="mono">${esc(r.server_url || "—")}<div class="t-sub" style="font-family:var(--font)">So erreichen die Agents diesen Server. Ändern unter <a href="/settings" data-go>Einstellungen</a>.</div></td></tr>
            <tr><td>Fingerabdruck</td><td><span class="mono small">${esc(r.fingerprint || "—")}</span><div class="t-sub">Der Agent prüft das Zertifikat dieses Servers anhand des Fingerabdrucks.</div></td></tr>
            <tr><td>Version</td><td>${esc(r.version || "—")}</td></tr>
            <tr><td>Updates</td><td>${r.auto_update ? `${pill("automatisch", "green")} <span class="small muted">Agents aktualisieren sich selbst auf diese Version.</span>` : `${pill("aus")} <span class="small muted">Einschalten unter <a href="/settings" data-go>Einstellungen</a>.</span>`}</td></tr>
          </table></div>
        <div class="panel flush"><div class="panel-head"><div class="panel-title">Agent-Dateien</div></div>
          <div class="table-wrap"><table class="resp"><thead><tr><th>System</th><th>Datei</th><th class="num">Größe</th><th>SHA-256</th><th></th></tr></thead><tbody>
          ${bins.map((b) => `<tr class="${b.available ? "" : "off"}"><td data-l="System"><b>Linux</b><div class="t-sub">${esc(ARCH_LABELS[b.arch] || b.arch)}</div></td>
            <td data-l="Datei" class="mono small">${esc(b.file)}</td><td data-l="Größe" class="num small">${b.available ? esc(fmtBytes(b.size)) : "—"}</td>
            <td data-l="SHA-256">${b.sha256 ? `<span class="mono small" title="${esc(b.sha256)}">${esc(b.sha256.slice(0, 12))}…</span>` : '<span class="muted">—</span>'}</td>
            <td class="act">${state.locked ? "" : b.available ? `<a class="btn gray sm" href="/agent/download/${enc(b.os)}/${enc(b.arch)}" download>${icon("download")} Laden</a>` : pill("fehlt", "rose")}</td></tr>`).join("")}</tbody></table></div>
          <p class="muted small" style="padding:12px 16px 16px;margin:0">Manuell: <code>PK95PATCH_KEY=SCHLÜSSEL pk95patch-agent install --server URL --fingerprint SHA256</code> · Entfernen: <code>pk95patch-agent uninstall</code> · Lokal testen: <code>pk95patch-agent scan</code></p></div>
        <div class="panel"><div class="panel-head"><div class="panel-title">Eigene Skripte vor und nach Updates</div></div>
          <p class="panel-intro" style="padding:0 16px">Skripte, die du auf dem Client ablegst, laufen bei jeder Installation (auch per Richtlinie und im Patchplan) – z. B. um eine Anwendung in den Wartungsmodus zu setzen. PK95 Patch schickt selbst nie Befehle; es führt nur aus, was auf dem Client liegt.</p>
          <table class="kv" style="margin:0 16px 8px">
            <tr><td>Linux</td><td><code>/etc/pk95patch/hooks/pre-upgrade.d/</code>, <code>post-upgrade.d/</code>, <code>pre-reboot.d/</code><div class="t-sub">ausführbar, Eigentümer root, nicht für Gruppe/andere beschreibbar</div></td></tr>
            <tr><td>Windows</td><td><code>C:\ProgramData\PK95Patch\hooks\pre-upgrade.d\</code> usw.<div class="t-sub"><code>.ps1</code>, <code>.cmd</code>, <code>.bat</code>; nur für Administratoren änderbar</div></td></tr>
            <tr><td>Ablauf</td><td class="small">Nach Namen sortiert, je höchstens 10 Minuten. Schlägt ein Vorher-Skript fehl (Exit-Code ≠ 0), wird nichts installiert bzw. nicht neu gestartet. Nachher-Skripte laufen immer, Fehler stehen im Auftrag. Umgebung: <code>PK95_PHASE</code>, <code>PK95_PACKAGES</code>, <code>PK95_RESULT</code>.</td></tr>
          </table></div>
      </div>
      <div data-agents>${agentPanel(agents, r.version)}</div>`;
    bindCopy(el);
    bindRowLinks(el);
    qs("[data-add]", el).onclick = addHost;
    qs("[data-rotate]", el).onclick = async (e) => {
      const btn = e.currentTarget;
      if (await confirmDialog({ title: "Neuen Anmeldeschlüssel erzeugen?", text: "Der bisherige Schlüssel funktioniert danach nicht mehr für neue Installationen. Angemeldete Agents bleiben verbunden.", button: "Neu erzeugen", tone: "", ic: "key" }))
        run(btn, async () => { await POST("/api/agents/key"); await draw(); }, "Neuer Anmeldeschlüssel erzeugt.");
    };
  };
  let autoUpd = true;
  const agentPanel = (agents, version) => `<div class="panel flush"><div class="panel-head"><div class="panel-title">Angemeldete Agents <span class="muted small">${agents.length}</span></div></div>
        ${agents.length ? `<div class="table-wrap"><table class="resp"><thead><tr><th>Zustand</th><th>Client</th><th>Betriebssystem</th><th>Agent</th><th>Letzter Kontakt</th></tr></thead><tbody>
        ${[...agents].sort(byName).map((h) => `<tr class="dt-row ${HTONE[h.state] || ""}" data-href="/hosts/${enc(h.id)}"><td data-l="Zustand">${hostPill(h.state)}</td><td data-l="Client"><a class="t-main" href="/hosts/${enc(h.id)}" data-go>${esc(h.name)}</a></td>
          <td data-l="Betriebssystem" class="small">${esc(h.os || "—")}</td><td data-l="Agent" class="mono small">${esc(h.agent_version || "—")}${h.agent_version && version && h.agent_version !== version ? " " + (autoUpd ? pill("wird aktualisiert", "blue") : pill("andere Version", "amber")) : ""}</td>
          <td data-l="Letzter Kontakt" class="small nowrap">${esc(fmtAgo(h.last_seen))}</td></tr>`).join("")}</tbody></table></div>` :
        `<div style="padding:0 16px 16px">${empty("Noch kein Agent angemeldet", "Führe den Befehl oben auf einem Client aus – er erscheint hier nach wenigen Sekunden.", "", "desktop")}</div>`}</div>`;
  el.innerHTML = pageHead("Agents & SSH", "Lade …");
  await draw();
  every(10000, token, async () => {
    const r = await GET("/api/agents");
    const box = qs("[data-agents]", el);
    if (token !== pageToken || !box) return;
    box.innerHTML = agentPanel(r.agents || [], r.version);
    bindRowLinks(box);
  });
};

// ---------- settings ----------
// ---------- updates of PK95 Patch itself (settings → Aktualisierung) ----------
// The server only asks; a helper with root rights installs (internal/selfupdate). While an update
// runs the panel polls, waits through the restart and reloads the page in the new version.
const UPD_STEPS = { download: "Die neue Version wird geladen.", verify: "Signatur und Prüfsummen stimmen, die neue Version wird vorbereitet.", restart: "Der Server startet neu." };
async function updatePanel(box, alive) {
  let info = await GET("/api/update"), polling = false, away = false;
  if (!alive()) return;
  const draw = () => {
    const i = info, busy = i.phase === "requested" || i.phase === "running";
    let phase = "";
    if (busy) phase = callout("", `Update auf ${esc(i.phase_version)} läuft`, `${away || i.phase === "requested" ? (away ? UPD_STEPS.restart : "Der Update-Helfer beginnt gleich.") : UPD_STEPS[i.step] || ""} Die Seite lädt danach von selbst neu.`);
    else if (i.phase === "failed" && i.phase_version !== i.current) phase = callout("red", `Update auf ${esc(i.phase_version)} fehlgeschlagen`, `${esc(i.phase_error)} ${i.restored ? `Die bisherige Version ${esc(i.current)} wurde zurückgeholt und läuft.` : `Es läuft weiterhin ${esc(i.current)}.`}`);
    const setup = i.available && !i.helper && i.source && !busy;
    box.innerHTML = `<div class="panel-head"><div class="panel-title">Aktualisierung</div></div>
      <table class="kv">
        <tr><td>Installiert</td><td>PK95 Patch ${esc(i.current)}</td></tr>
        <tr><td>Neueste Version</td><td>${i.latest ? `${esc(i.latest)} ${busy ? "" : i.available ? pill("Neu", "blue") : pill("Aktuell", "green")}${i.released ? ` <span class="muted small">vom ${esc(fmtTime(i.released, true))}</span>` : ""}` : '<span class="muted">noch nicht nachgesehen</span>'}</td></tr>
        <tr><td>Zuletzt nachgesehen</td><td>${i.checked ? esc(fmtTime(i.checked, true)) : "—"}${i.error ? `<div class="bad small">${esc(i.error)}</div>` : ""}</td></tr>
      </table>${phase}
      ${i.available && i.notes ? `<div class="section"><div class="section-title">Neu in ${esc(i.latest)}</div><div class="upd-notes">${esc(i.notes)}</div></div>` : ""}
      ${setup ? (i.container ? `<div class="section"><div class="section-title">Im Container aktualisieren</div><p class="hint">Ein Container kann sich nicht selbst austauschen. Im Ordner der compose-Datei ausführen:</p>${codeBlock("docker compose pull && docker compose up -d")}</div>`
        : `<div class="section"><div class="section-title">Installation per Klick einrichten</div><p class="hint">PK95 Patch darf sein eigenes Programm nicht ändern. Das übernimmt ein Helfer mit Root-Rechten, der nur signierte, neuere Versionen annimmt. Einmalig auf diesem Server als root ausführen, danach die Seite neu laden:</p>${codeBlock("pk95patch update-helper install")}</div>`) : ""}
      <div class="upd-act">
        ${i.available && (i.helper || !setup) ? `<button class="btn" type="button" data-upd-install ${i.can_install ? "" : "disabled"}>${icon("download")} Version ${esc(i.latest)} installieren</button>` : ""}
        <button class="btn gray" type="button" data-upd-check ${busy || !i.source ? "disabled" : ""}>${icon("refresh")} Nach Updates suchen</button>
        ${!busy && i.reason && (!i.source || i.available && i.helper && !i.can_install) ? `<span class="muted small">${esc(i.reason)}</span>` : ""}
      </div>
      ${i.source ? field({ name: "auto_check", label: "Alle 12 Stunden nach neuen Versionen sehen", type: "checkbox", value: i.auto_check, wide: true, hint: "Übertragen wird nur die Versionsnummer, an GitHub. Ruht, solange der Abgleich mit OSV.dev und endoflife.date abgeschaltet ist." }) : ""}
      ${i.source && i.helper ? `${field({ name: "auto_install", label: "Neue Versionen automatisch installieren", type: "checkbox", value: i.auto_install, wide: true, hint: "Der Server startet dabei neu und ist etwa eine halbe Minute nicht erreichbar. Startet die neue Version nicht, kommt die bisherige zurück." })}
        <div data-upd-auto ${i.auto_install ? "" : "hidden"}>${field({ name: "auto_start", label: "Täglich ab", type: "time", value: i.auto_start, hint: "Zwei Stunden lang. Laufende Aufträge, ein laufender Proxmox-Patchplan und Sperrzeiten für alle Richtlinien gehen vor, dann klappt es am nächsten Tag." })}
        ${i.auto_install && !i.auto_check ? callout("yellow", "Pausiert", "Ohne die regelmäßige Suche nach neuen Versionen wird nichts automatisch installiert.") : ""}
        ${i.auto_held ? callout("yellow", `Version ${esc(i.latest)} wird nicht noch einmal automatisch versucht`, "Der letzte Versuch ist fehlgeschlagen. Du kannst sie oben von Hand installieren, sonst geht es mit der nächsten Version weiter.") : ""}</div>` : ""}`;
    bindCopy(box);
    const ib = qs("[data-upd-install]", box);
    if (ib) ib.onclick = async () => {
      if (!await confirmDialog({ title: `Version ${i.latest} installieren?`, text: "Der Server startet dabei neu und ist etwa eine halbe Minute nicht erreichbar. Startet die neue Version nicht, kommt die bisherige zurück. Danach aktualisieren sich die Agents.", button: "Installieren", tone: "", ic: "download" })) return;
      await run(ib, async () => { info = await POST("/api/update/install"); draw(); poll(); });
    };
    qs("[data-upd-check]", box).onclick = (e) => run(e.currentTarget, async () => { info = await POST("/api/update/check"); draw(); if (!info.error && !info.available) toast("PK95 Patch ist aktuell."); });
    const ac = qs('[name="auto_check"]', box);
    if (ac) ac.onchange = () => run(null, async () => { info = await PUT("/api/update", { auto_check: ac.checked }); draw(); }, "Gespeichert.");
    const ai = qs('[name="auto_install"]', box), at = qs('[name="auto_start"]', box);
    if (ai) ai.onchange = () => run(null, async () => {
      try { info = await PUT("/api/update", { auto_install: ai.checked, auto_start: at.value || info.auto_start }); } finally { draw(); }
    }, "Gespeichert.");
    // the time is saved when the field is left: "change" comes with every digit, and redrawing would take the focus
    if (at) at.onblur = () => {
      if (!at.value) at.value = info.auto_start;
      if (at.value !== info.auto_start) run(null, async () => { try { info = await PUT("/api/update", { auto_start: at.value }); } finally { at.value = info.auto_start; } }, "Gespeichert.");
    };
  };
  const poll = () => {
    if (polling) return;
    polling = true;
    const before = info.current;
    const next = async () => {
      if (!alive()) return;
      try {
        const n = await GET("/api/update");
        away = false;
        // the helper still watches the new version for some seconds
        if (n.current !== before && n.phase !== "running") { location.reload(); return; }
        info = { ...n, current: before };
        if (n.phase !== "requested" && n.phase !== "running") { polling = false; info = n; draw(); return; }
      } catch (e) {
        if (e.status === 401) return;
        away = true;
      }
      if (!alive()) return;
      draw();
      setTimeout(next, 2000);
    };
    setTimeout(next, 1000);
  };
  draw();
  if (info.phase === "requested" || info.phase === "running") poll();
}

// tabbar: tabs below the page head (same as PK95 ProxBackup); tabs are [path, label, icon].
function tabbar(base, tabs, cur, label, dot = "") {
  return `<nav class="tabbar" aria-label="${esc(label)}">${tabs.map(([k, l, ic]) =>
    `<a href="${base}${k ? "/" + k : ""}" data-go ${k === cur ? 'aria-current="page"' : ""}>${icon(ic)}<span>${esc(l)}</span>${k && k === dot ? '<span class="tab-dot" data-tab-dot hidden></span>' : ""}</a>`).join("")}</nav>`;
}
const tabOf = (base, tabs) => {
  const k = location.pathname.slice(base.length).replace(/^\//, "").split("/")[0];
  return (tabs.find((t) => t[0] === k) || tabs[0])[0];
};

// ---------- Einstellungen ----------
const SET_TABS = [["", "Allgemein", "cog"], ["update", "Aktualisierung", "download"], ["account", "Anmeldung", "key"], ["system", "System", "server"]];
const SET_PAGES = {};

PAGES["/settings"] = async (el, token) => {
  // older links pointed at the update panel with #update
  if (location.hash === "#update" && location.pathname === "/settings") history.replaceState({}, "", "/settings/update");
  const cur = tabOf("/settings", SET_TABS);
  const r = await GET("/api/settings");
  if (token !== pageToken) return;
  el.innerHTML = pageHead("Einstellungen", "") + tabbar("/settings", SET_TABS, cur, "Bereiche der Einstellungen", "update") + `<div data-tab></div>`;
  GET("/api/update").then((u) => { const d = qs("[data-tab-dot]", el); if (d && u.available && cur !== "update") d.hidden = false; }).catch(() => {});
  const on = qs('.tabbar [aria-current="page"]', el);
  if (on) on.scrollIntoView({ block: "nearest", inline: "center" });
  await SET_PAGES[cur](qs("[data-tab]", el), r, token);
};

SET_PAGES[""] = async (box, r) => {
  const s = r.settings;
  box.innerHTML = `<div class="grid set-one"><div class="panel"><div class="panel-head"><div class="panel-title">Allgemein</div></div>
      <form data-general novalidate><div class="form-error" hidden></div><div class="form-grid">
        ${field({ name: "instance", label: "Name dieser Installation", value: r.env_instance || s.instance, hint: r.env_instance ? "Gesetzt über PK95PATCH_INSTANCE." : "Erscheint oben neben dem Logo, z. B. der Kundenname." })}
        ${field({ name: "public_url", label: "Adresse für Agents", value: r.env_public_url || s.public_url, mono: true, placeholder: "https://patch.example.de:8445", hint: r.env_public_url ? "Gesetzt über PK95PATCH_PUBLIC_URL." : "Leer = aus der Adresse im Browser." })}
        ${field({ name: "scan_interval", label: "Prüfen alle … Stunden", type: "number", value: s.scan_interval, min: 1, max: 48, hint: "Wie oft Paketlisten und verfügbare Updates gelesen werden." })}
        ${field({ name: "keep_days", label: "Verlauf aufbewahren (Tage)", type: "number", value: s.keep_days, min: 7, max: 3650 })}
        ${field({ name: "agent_update", type: "checkbox", label: "Agents automatisch aktualisieren", value: !s.no_agent_update, wide: true, hint: "Läuft ein Agent mit einer anderen Version als dieser Server, lädt er die neue Version (SHA-256 geprüft), tauscht sich aus und startet neu – nur wenn gerade kein Auftrag läuft." })}
        ${field({ name: "online", type: "checkbox", label: "Sicherheitslücken und Support-Ende abgleichen", value: s.online, wide: true, hint: "Fragt OSV.dev und endoflife.date nach den Versionen der wichtigen Pakete (nur Paketname, Version und Distribution werden übertragen)." })}
      </div><div style="margin-top:16px"><button class="btn" type="submit">Speichern</button></div></form></div></div>`;
  const gf = qs("[data-general]", box);
  gf.onsubmit = async (e) => {
    e.preventDefault();
    const v = formValues(gf);
    try {
      showErrors(gf, null);
      const body = { ...s, ...v, scan_interval: Number(v.scan_interval), keep_days: Number(v.keep_days), no_agent_update: !v.agent_update };
      delete body.agent_update;
      await PUT("/api/settings", body);
      Object.assign(s, body);
      if (!r.env_instance) setInstance(v.instance);
      toast("Gespeichert.");
    } catch (err) { showErrors(gf, err); }
  };
};

SET_PAGES.update = async (box, r, token) => {
  box.innerHTML = `<div class="grid set-one"><div class="panel" data-update>${loadingPanel()}</div></div>`;
  await updatePanel(qs("[data-update]", box), () => token === pageToken);
};

SET_PAGES.account = async (box, r) => {
  box.innerHTML = `<div class="grid">
    <div class="panel"><div class="panel-head"><div class="panel-title">Passwort ändern</div></div>
      <form data-pw novalidate><div class="form-error" hidden></div><div class="form-grid">
        ${field({ name: "old", label: "Aktuelles Passwort", type: "password", autocomplete: "current-password" })}
        ${field({ name: "new", label: "Neues Passwort", type: "password", autocomplete: "new-password", hint: "Mindestens 10 Zeichen. Passkeys bleiben gültig." })}
      </div><div style="margin-top:16px"><button class="btn" type="submit">Passwort ändern</button></div></form></div>
    <div class="panel" data-passkeys></div>
    <div class="panel"><div class="panel-head"><div class="panel-title">Abmeldung</div></div>
      <form data-sessions novalidate><div class="form-error" hidden></div><div class="form-grid">
        ${field({ name: "idle_minutes", label: "Ohne Benutzung abmelden nach", type: "select", value: r.sessions.idle_minutes, options: r.session_choices.idle_minutes.slice().sort((a, b) => a - b).map((m) => [m, m < 60 ? `${m} Minuten` : m === 60 ? "1 Stunde" : `${m / 60} Stunden`]), hint: "Seiten, die sich selbst aktualisieren, zählen nicht als Benutzung. Zwei Minuten vorher fragt die Oberfläche nach." })}
        ${field({ name: "max_hours", label: "Höchstens angemeldet", type: "select", value: r.sessions.max_hours, options: r.session_choices.max_hours.slice().sort((a, b) => a - b).map((h) => [h, h % 24 ? `${h} Stunden` : h === 24 ? "1 Tag" : `${h / 24} Tage`]), hint: "Danach ist eine neue Anmeldung nötig, auch bei Benutzung." })}
      </div><div style="margin-top:16px"><button class="btn" type="submit">Speichern</button></div></form></div></div>`;
  const pf = qs("[data-pw]", box);
  pf.onsubmit = async (e) => {
    e.preventDefault();
    try { showErrors(pf, null); await POST("/api/account/password", formValues(pf)); pf.reset(); toast("Passwort geändert."); }
    catch (err) { showErrors(pf, err); }
  };
  const sf = qs("[data-sessions]", box);
  sf.onsubmit = async (e) => {
    e.preventDefault();
    const v = formValues(sf);
    try { showErrors(sf, null); await PUT("/api/settings/sessions", { idle_minutes: Number(v.idle_minutes), max_hours: Number(v.max_hours) }); toast("Gespeichert. Gilt sofort für alle Anmeldungen."); }
    catch (err) { showErrors(sf, err); }
  };
  await passkeyPanel(qs("[data-passkeys]", box));
};

SET_PAGES.system = async (box, r) => {
  const sys = r.system || {};
  box.innerHTML = `<div class="grid set-one"><div class="panel"><div class="panel-head"><div class="panel-title">System</div></div><table class="kv">
      <tr><td>Version</td><td>PK95 Patch ${esc(sys.version)}${sys.demo ? " " + pill("Demo", "blue") : ""}</td></tr>
      <tr><td>Rechner</td><td>${esc(sys.hostname)}</td></tr>
      <tr><td>Datenverzeichnis</td><td class="mono small">${esc(sys.data_dir)}</td></tr>
      <tr><td>Zeitzone</td><td>${esc(sys.time_zone)} <span class="muted small">– Wartungsfenster gelten in dieser Zeit (Umgebungsvariable TZ)</span></td></tr>
      <tr><td>HTTPS</td><td>${sys.tls ? `aktiv<div class="t-sub mono">${esc(sys.fingerprint)}</div>${sys.cert_untrusted ? callout("yellow", "Eigenes Zertifikat ohne Vertrauen", "Dieser Server vertraut dem Zertifikat nicht (unbekannte CA, fehlende Zwischenzertifikate oder abgelaufen). Neue Agents merken sich deshalb genau dieses Zertifikat und verlieren nach dessen Erneuerung den Kontakt. Die CA auf Server und Clients hinterlegen, den Server neu starten und erst dann Agents installieren.") : ""}` : "aus (hinter Reverse-Proxy)"}</td></tr>
      <tr><td>SSH-Schlüssel</td><td><span class="mono small">${esc(r.key_fingerprint || "in der Demo nicht sichtbar")}</span><div class="t-sub">Datei ssh_ed25519 im Datenverzeichnis</div></td></tr>
    </table></div></div>`;
};

// ---------- Benachrichtigungen ----------
const NOTIFY_TABS = [["", "Kanäle", "bell"], ["events", "Was melden", "list"], ["reports", "Berichte", "calendar"]];
const NOTIFY_PAGES = {};

PAGES["/notifications"] = async (el, token) => {
  const cur = tabOf("/notifications", NOTIFY_TABS);
  const r = await GET("/api/settings");
  if (token !== pageToken) return;
  el.innerHTML = pageHead("Benachrichtigungen", "Was innerhalb von 30 Sekunden anfällt, kommt als eine Nachricht – nach einem Wartungsfenster also keine Flut.") +
    tabbar("/notifications", NOTIFY_TABS, cur, "Bereiche der Benachrichtigungen") + `<div data-tab></div>`;
  const n = r.settings.notify || {};
  // every tab saves the whole notification settings: its own fields over the stored ones
  // (empty secrets stay unchanged as long as the destination does)
  const save = async (form, v, msg = "Benachrichtigungen gespeichert.") => {
    try { showErrors(form, null); await PUT("/api/settings/notify", { ...n, ...v }); Object.assign(n, v); toast(msg); return true; }
    catch (err) { showErrors(form, err); return false; }
  };
  await NOTIFY_PAGES[cur](qs("[data-tab]", el), r, n, save);
};

NOTIFY_PAGES[""] = async (box, r, n, save) => {
  const has = r.has || {};
  box.innerHTML = `<form data-notify novalidate><div class="form-error notify-err" hidden></div><div class="grid">
    <div class="panel"><div class="panel-head"><div class="panel-title">E-Mail</div></div><div class="form-grid">
      ${field({ name: "mail_enabled", label: "Per E-Mail", type: "checkbox", value: n.mail_enabled, wide: true })}
      ${field({ name: "smtp_host", label: "SMTP-Server", value: n.smtp_host, mono: true, placeholder: "smtp.example.de" })}
      ${field({ name: "smtp_port", label: "Port", type: "number", value: n.smtp_port || 587 })}
      ${field({ name: "smtp_security", label: "Verschlüsselung", type: "select", value: n.smtp_security || "starttls", options: [["starttls", "STARTTLS (587)"], ["tls", "TLS (465)"], ["none", "keine"]] })}
      ${field({ name: "smtp_user", label: "Benutzer", value: n.smtp_user })}
      ${field({ name: "smtp_password", label: "Passwort", type: "password", placeholder: has.smtp_password ? "unverändert" : "" })}
      ${field({ name: "mail_from", label: "Absender", value: n.mail_from, placeholder: "patch@example.de" })}
      ${field({ name: "mail_to", label: "Empfänger", value: n.mail_to, placeholder: "ich@example.de, …", wide: true })}
      ${field({ name: "mail_links", label: "Knopf „Ansehen“ in Mails", type: "checkbox", value: n.mail_links, wide: true, hint: "Nur sinnvoll, wenn die Empfänger sich bei PK95 Patch anmelden können." })}
    </div></div>
    <div class="set-col">
      <div class="panel"><div class="panel-head"><div class="panel-title">Telegram</div></div><div class="form-grid">
        ${field({ name: "telegram_enabled", label: "Per Telegram", type: "checkbox", value: n.telegram_enabled, wide: true, hint: "Bot bei @BotFather anlegen (/newbot), Token eintragen und „Chat-ID ermitteln“ – die Seite nennt dann einen Code, den du dem Bot schickst." })}
        ${field({ name: "telegram_token", label: "Bot-Token", type: "password", mono: true, placeholder: has.telegram_token ? "unverändert" : "123456789:AA…", wide: true })}
        ${field({ name: "telegram_chat", label: "Chat-ID", value: n.telegram_chat, mono: true, placeholder: "z. B. 123456789 oder -100…", button: "Chat-ID ermitteln", wide: true })}
        ${field({ type: "html", name: "telegram_found", wide: true, html: `<div data-tg-chats></div>` })}
      </div></div>
      <div class="panel"><div class="panel-head"><div class="panel-title">Push</div></div><div class="form-grid">
        ${field({ name: "hook_enabled", label: "Per Push (ntfy, Gotify, Webhook)", type: "checkbox", value: n.hook_enabled, wide: true })}
        ${field({ name: "hook_kind", label: "Art", type: "select", value: n.hook_kind || "ntfy", options: [["ntfy", "ntfy"], ["gotify", "Gotify"], ["json", "Webhook (JSON)"]] })}
        ${field({ name: "hook_token", label: "Token (optional)", type: "password", placeholder: has.hook_token ? "unverändert" : "" })}
        ${field({ name: "hook_url", label: "URL", value: n.hook_url, mono: true, placeholder: "https://ntfy.sh/mein-thema", wide: true })}
      </div></div>
    </div></div>
    <div class="notify-actions"><button class="btn" type="submit">Speichern</button><button class="btn gray" type="button" data-ntest>Testnachricht senden</button>
      <span class="muted small">Die Testnachricht prüft die Eingaben, ohne zu speichern.</span></div></form>`;
  const nf = qs("[data-notify]", box);
  const nv = () => {
    const v = formValues(nf);
    delete v.tg_pick; delete v.telegram_found;
    v.smtp_port = Number(v.smtp_port) || 587;
    return v;
  };
  nf.onsubmit = async (e) => {
    e.preventDefault();
    const v = nv();
    if (!(await save(nf, v))) return;
    // a saved secret is not kept in the page: empty again means "unchanged"
    ["smtp_password", "hook_token", "telegram_token"].forEach((k) => { const i = qs(`[name="${k}"]`, nf); if (i.value) { i.value = ""; i.placeholder = "unverändert"; } n[k] = ""; });
  };
  qs("[data-ntest]", nf).onclick = (e) => run(e.currentTarget, async () => {
    showErrors(nf, null);
    try { await POST("/api/settings/notify/test", { ...n, ...nv() }); toast("Testnachricht verschickt."); } catch (err) { showErrors(nf, err); }
  });
  const tgBtn = qs('[data-fbtn="telegram_chat"]', nf), tgBox = qs("[data-tg-chats]", nf);
  // The chat must prove it is ours: only chats that sent this code count (anyone can write to a bot).
  const tgCode = "pk95-" + Array.from(crypto.getRandomValues(new Uint8Array(8)), (b) => "abcdefghijkmnpqrstuvwxyz23456789"[b % 32]).join("");
  const tgHow = `Schick dem Bot in Telegram diesen Befehl – für eine Gruppe oder einen Kanal dort hinein: <code class="mono">/pk95 ${tgCode}</code>. Dann noch einmal „Chat-ID ermitteln“.`;
  tgBtn.onclick = () => run(tgBtn, async () => {
    showErrors(nf, null);
    tgBox.innerHTML = "";
    let res;
    try { res = await POST("/api/settings/telegram/chats", { token: qs('[name="telegram_token"]', nf).value, code: tgCode }); } catch (err) { showErrors(nf, err); return; }
    const chats = res.chats || [];
    const set1 = (c) => { qs('[name="telegram_chat"]', nf).value = String(c.id); qs('[name="telegram_enabled"]', nf).checked = true; tgBox.innerHTML = ""; toast(`Chat „${c.title || c.id}“ übernommen – jetzt speichern.`); };
    if (!chats.length) { tgBox.innerHTML = callout("yellow", "Noch kein Chat mit dem Code", tgHow); return; }
    if (chats.length === 1) { set1(chats[0]); return; }
    const kind = { private: "Person", group: "Gruppe", supergroup: "Gruppe", channel: "Kanal" };
    tgBox.innerHTML = `<div class="fl">Welcher Chat?</div><div class="radio-cards">${chats.map((c, i) => `<label class="radio-card"><input type="radio" name="tg_pick" value="${i}"><span><b>${esc(c.title || String(c.id))}</b><small>${esc(kind[c.type] || c.type)} · <span class="mono">${esc(c.id)}</span></small></span></label>`).join("")}</div>`;
    qsa('[name="tg_pick"]', tgBox).forEach((x) => x.onchange = () => set1(chats[+x.value]));
  });
};

NOTIFY_PAGES.events = async (box, r, n, save) => {
  box.innerHTML = `<form data-kinds novalidate><div class="form-error notify-err" hidden></div><div class="grid set-one"><div class="panel"><div class="panel-head"><div class="panel-title">Benachrichtigen bei</div></div>
      <p class="panel-intro">Was über die eingerichteten Kanäle gemeldet wird. Alles andere steht nur unter Ereignisse.</p>
      <div class="kind-list">${(r.alert_kinds || []).map((k) => `<label class="check"><input type="checkbox" data-kind="${esc(k.key)}" ${(n.kinds || {})[k.key] ? "checked" : ""}><span class="ct"><span>${esc(k.label)}</span>${k.hint ? `<small>${esc(k.hint)}</small>` : ""}</span></label>`).join("")}</div>
      <div style="margin-top:16px"><button class="btn" type="submit">Speichern</button></div></div></div></form>`;
  const kf = qs("[data-kinds]", box);
  kf.onsubmit = (e) => { e.preventDefault(); save(kf, { kinds: Object.fromEntries(qsa("[data-kind]", kf).map((c) => [c.dataset.kind, c.checked])) }); };
};

NOTIFY_PAGES.reports = async (box, r, n, save) => {
  box.innerHTML = `<form data-reports novalidate><div class="form-error notify-err" hidden></div><div class="grid set-one"><div class="panel"><div class="panel-head"><div class="panel-title">Berichte</div></div><div class="form-grid">
      ${field({ name: "digest", label: "Zusammenfassung verschicken", type: "select", value: n.digest || "off", options: [["off", "Nein"], ["daily", "Täglich"], ["weekly", "Wöchentlich (montags)"]], hint: "Stand aller Clients: Sicherheitsupdates, Neustarts, behebbare Lücken, Support-Ende, Fehler – und was installiert wurde." })}
      ${field({ name: "digest_hour", label: "Uhrzeit", type: "select", value: n.digest_hour ?? 7, options: [...Array(24).keys()].map((h) => [h, `${String(h).padStart(2, "0")}:00 Uhr`]) })}
      ${field({ name: "report", label: "Monatlichen Patch-Bericht als PDF verschicken", type: "checkbox", value: !!n.report, wide: true, hint: "Am 1. des Monats zur gewählten Uhrzeit: Installationen, aktualisierte Pakete pro Client, Neustarts, offene Punkte des Vormonats – als PDF-Anhang (Mail, Telegram)." })}
    </div><div class="flex" style="margin-top:16px;flex-wrap:wrap;gap:8px"><button class="btn" type="submit">Speichern</button>
      <a class="btn gray" href="/api/notify/digest" target="_blank" rel="noopener">${icon("eye")} Bericht ansehen</a><button class="btn gray" type="button" data-dsend>${icon("bell")} Bericht jetzt senden</button><button class="btn gray" type="button" data-report>${icon("download")} Patch-Bericht (PDF)…</button></div></div></div></form>`;
  const rf = qs("[data-reports]", box);
  rf.onsubmit = (e) => {
    e.preventDefault();
    const v = formValues(rf);
    save(rf, { digest: v.digest, digest_hour: Number(v.digest_hour) || 0, report: !!v.report });
  };
  qs("[data-report]", rf).onclick = () => reportDialog();
  qs("[data-dsend]", rf).onclick = (e) => run(e.currentTarget, async () => {
    await POST(`/api/notify/digest?period=${qs('[name="digest"]', rf).value === "weekly" ? "weekly" : "daily"}`);
  }, "Bericht verschickt (mit den gespeicherten Einstellungen).");
};

render();
