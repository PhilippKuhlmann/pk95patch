// Helpers of the web UI on top of PK95 Design (ui/, copied unchanged from ~/code/pk95design).
// PK95 Monitoring has the same file: keep them identical, nothing in it may know this app.
"use strict";

const ICONS = {
  "sitemap": "M9 3.75h6v4.5H9v-4.5zM3 15.75h6v4.5H3v-4.5zM15 15.75h6v4.5h-6v-4.5zM12 8.25V12M6 15.75V12h12v3.75",
"home": "M2.25 12l8.954-8.955c.44-.439 1.152-.439 1.591 0L21.75 12M4.5 9.75v10.125c0 .621.504 1.125 1.125 1.125H9.75v-4.875c0-.621.504-1.125 1.125-1.125h2.250c.621 0 1.125.504 1.125 1.125V21h4.125c.621 0 1.125-.504 1.125-1.125V9.75M8.25 21h8.25",
"apps": "M3.75 6A2.25 2.25 0 016 3.75h2.25A2.25 2.25 0 0110.5 6v2.25a2.25 2.25 0 01-2.25 2.25H6a2.25 2.25 0 01-2.25-2.25V6zM3.75 15.75A2.25 2.25 0 016 13.5h2.25a2.25 2.25 0 012.25 2.25V18a2.25 2.25 0 01-2.25 2.25H6A2.25 2.25 0 013.75 18v-2.25zM13.5 6a2.25 2.25 0 012.25-2.25H18A2.25 2.25 0 0120.25 6v2.25A2.25 2.25 0 0118 10.5h-2.25a2.25 2.25 0 01-2.25-2.25V6zM13.5 15.75a2.25 2.25 0 012.25-2.25H18a2.25 2.25 0 012.25 2.25V18A2.25 2.25 0 0118 20.25h-2.25A2.25 2.25 0 0113.5 18v-2.25z",
"server": "M21.75 17.25v-.228a4.5 4.5 0 00-.12-1.03l-2.268-9.64a3.375 3.375 0 00-3.285-2.602H7.923a3.375 3.375 0 00-3.285 2.602l-2.268 9.64a4.5 4.5 0 00-.12 1.03v.228m19.5 0a3 3 0 01-3 3H5.25a3 3 0 01-3-3m19.5 0a3 3 0 00-3-3H5.25a3 3 0 00-3 3m16.5 0h.008v.008h-.008v-.008zm-3 0h.008v.008h-.008v-.008z",
"rocket": "M15.59 14.37a6 6 0 01-5.84 7.38v-4.8m5.84-2.58a14.98 14.98 0 006.16-12.12A14.98 14.98 0 009.631 8.41m5.96 5.96a14.926 14.926 0 01-5.841 2.58m-.119-8.54a6 6 0 00-7.381 5.84h4.8m2.581-5.84a14.927 14.927 0 00-2.58 5.84m2.699 2.7c-.103.021-.207.041-.311.06a15.09 15.09 0 01-2.448-2.448 14.9 14.9 0 01.06-.312m-2.24 2.39a4.493 4.493 0 00-1.757 4.306 4.493 4.493 0 004.306-1.758M16.5 9a1.5 1.5 0 11-3 0 1.5 1.5 0 013 0z",
"cog": "M9.594 3.94c.09-.542.56-.94 1.11-.94h2.593c.55 0 1.02.398 1.11.94l.213 1.281c.063.374.313.686.645.87.074.04.147.083.22.127.324.196.72.257 1.075.124l1.217-.456a1.125 1.125 0 011.37.49l1.296 2.247a1.125 1.125 0 01-.26 1.431l-1.003.827c-.293.24-.438.613-.431.992a6.759 6.759 0 010 .255c-.007.378.138.75.43.99l1.005.828c.424.35.534.954.26 1.43l-1.298 2.247a1.125 1.125 0 01-1.369.491l-1.217-.456c-.355-.133-.75-.072-1.076.124a6.57 6.57 0 01-.22.128c-.331.183-.581.495-.644.869l-.213 1.28c-.09.543-.56.941-1.11.941h-2.594c-.55 0-1.02-.398-1.11-.94l-.213-1.281c-.062-.374-.312-.686-.644-.87a6.52 6.52 0 01-.22-.127c-.325-.196-.72-.257-1.076-.124l-1.217.456a1.125 1.125 0 01-1.369-.49l-1.297-2.247a1.125 1.125 0 01.26-1.431l1.004-.827c.292-.24.437-.613.43-.992a6.932 6.932 0 010-.255c.007-.378-.138-.75-.43-.99l-1.004-.828a1.125 1.125 0 01-.26-1.43l1.297-2.247a1.125 1.125 0 011.37-.491l1.216.456c.356.133.751.072 1.076-.124.072-.044.146-.087.22-.128.332-.183.582-.495.644-.869l.214-1.281z M15 12a3 3 0 11-6 0 3 3 0 016 0z",
"plus": "M12 4.5v15m7.5-7.5h-15",
"minus": "M19.5 12h-15",
"enlarge": "M3.75 3.75v4.5m0-4.5h4.5m-4.5 0L9 9M3.75 20.25v-4.5m0 4.5h4.5m-4.5 0L9 15M20.25 3.75h-4.5m4.5 0v4.5m0-4.5L15 9m5.25 11.25h-4.5m4.5 0v-4.5m0 4.5L15 15",
"reduce": "M9 9V4.5M9 9H4.5M9 9L3.75 3.75M9 15v4.5M9 15H4.5M9 15l-5.25 5.25M15 9h4.5M15 9V4.5M15 9l5.25-5.25M15 15h4.5M15 15v4.5m0-4.5l5.25 5.25",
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
"users": "M15 19.128a9.38 9.38 0 002.625.372 9.337 9.337 0 004.121-.952 4.125 4.125 0 00-7.533-2.493M15 19.128v-.003c0-1.113-.285-2.16-.786-3.07M15 19.128v.106A12.318 12.318 0 018.624 21c-2.331 0-4.512-.645-6.374-1.766l-.001-.109a6.375 6.375 0 0111.964-3.07M12 6.375a3.375 3.375 0 11-6.75 0 3.375 3.375 0 016.75 0zm8.25 2.25a2.625 2.625 0 11-5.25 0 2.625 2.625 0 015.25 0z",
"user": "M15.75 6a3.75 3.75 0 11-7.5 0 3.75 3.75 0 017.5 0zM4.5 20.25a7.5 7.5 0 0115 0",
"sparkles": "M9.813 15.904L9 18.75l-.813-2.846a4.5 4.5 0 00-3.09-3.09L2.25 12l2.846-.813a4.5 4.5 0 003.09-3.09L9 5.25l.813 2.846a4.5 4.5 0 003.09 3.09L15.75 12l-2.846.813a4.5 4.5 0 00-3.09 3.09z",
"list": "M8.25 6.75h12M8.25 12h12m-12 5.25h12M3.75 6.75h.007v.008H3.75V6.75zm.375 0a.375.375 0 11-.75 0 .375.375 0 01.75 0zM3.75 12h.007v.008H3.75V12zm.375 0a.375.375 0 11-.75 0 .375.375 0 01.75 0zm-.375 5.25h.007v.008H3.75v-.008zm.375 0a.375.375 0 11-.75 0 .375.375 0 01.75 0z",
"link": "M13.19 8.688a4.5 4.5 0 011.242 7.244l-4.5 4.5a4.5 4.5 0 01-6.364-6.364l1.757-1.757m13.35-.622l1.757-1.757a4.5 4.5 0 00-6.364-6.364l-4.5 4.5a4.5 4.5 0 001.242 7.244",
"signal": "M9.348 14.651a3.75 3.75 0 010-5.303m5.304 0a3.75 3.75 0 010 5.303m-7.425 2.122a6.75 6.75 0 010-9.546m9.546 0a6.75 6.75 0 010 9.546M5.106 18.894c-3.808-3.808-3.808-9.98 0-13.789m13.788 0c3.808 3.808 3.808 9.981 0 13.79M12 12h.008v.007H12V12zm.375 0a.375.375 0 11-.75 0 .375.375 0 01.75 0z",
"info": "M11.25 11.25l.041-.02a.75.75 0 011.063.852l-.708 2.836a.75.75 0 001.063.853l.041-.021M21 12a9 9 0 11-18 0 9 9 0 0118 0zm-9-3.75h.008v.008H12V8.25z",
"shield": "M9 12.75L11.25 15 15 9.75m-3-7.036A11.959 11.959 0 013.598 6 11.99 11.99 0 003 9.749c0 5.592 3.824 10.29 9 11.623 5.176-1.332 9-6.03 9-11.622 0-1.31-.21-2.571-.598-3.751h-.152c-3.196 0-6.1-1.248-8.25-3.285z",
"chevron-up": "M4.5 15.75l7.5-7.5 7.5 7.5",
"chevron-down": "M19.5 8.25l-7.5 7.5-7.5-7.5",
"chevron-left": "M15.75 19.5L8.25 12l7.5-7.5",
"chevron-right": "M8.25 4.5l7.5 7.5-7.5 7.5",
"zoom-out": "M21 21l-5.197-5.197m0 0A7.5 7.5 0 105.196 5.196a7.5 7.5 0 0010.607 10.607zM13.5 10.5h-6",
"arrow-down": "M19.5 13.5L12 21m0 0l-7.5-7.5M12 21V3",
"arrow-right": "M13.5 4.5L21 12m0 0l-7.5 7.5M21 12H3",
"arrow-up": "M4.5 10.5L12 3m0 0l7.5 7.5M12 3v18",
"arrow-left": "M10.5 19.5L3 12m0 0l7.5-7.5M3 12h18",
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
"move": "M12 3v18M3 12h18M9.5 5.5L12 3l2.5 2.5M9.5 18.5L12 21l2.5-2.5M5.5 9.5L3 12l2.5 2.5M18.5 9.5L21 12l-2.5 2.5",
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
"switch": "M3.75 7.5h16.5a1.5 1.5 0 011.5 1.5v6a1.5 1.5 0 01-1.5 1.5H3.75a1.5 1.5 0 01-1.5-1.5V9a1.5 1.5 0 011.5-1.5zM6 10.5v3M9 10.5v3M12 10.5v3M15 10.5v3M18.375 12h.008",
"wifi": "M8.288 15.038a5.25 5.25 0 017.424 0M5.106 11.856c3.807-3.808 9.98-3.808 13.788 0M1.924 8.674c5.565-5.565 14.587-5.565 20.152 0M12.53 18.22l-.53.53-.53-.53a.75.75 0 011.06 0z",
"laptop": "M5.25 5.25h13.5a.75.75 0 01.75.75v9.75h-15V6a.75.75 0 01.75-.75zM2.25 15.75h19.5v1.5a1.5 1.5 0 01-1.5 1.5H3.75a1.5 1.5 0 01-1.5-1.5v-1.5z",
"camera": "M15.75 10.5l4.72-4.72a.75.75 0 011.28.53v11.38a.75.75 0 01-1.28.53l-4.72-4.72M4.5 18.75h9a2.25 2.25 0 002.25-2.25v-9a2.25 2.25 0 00-2.25-2.25h-9A2.25 2.25 0 002.25 7.5v9a2.25 2.25 0 002.25 2.25z",
"phone": "M2.25 6.75c0 8.284 6.716 15 15 15h2.25a2.25 2.25 0 002.25-2.25v-1.372c0-.516-.351-.966-.852-1.091l-4.423-1.106c-.44-.11-.902.055-1.173.417l-.97 1.293c-.282.376-.769.542-1.21.38a12.035 12.035 0 01-7.143-7.143c-.162-.441.004-.928.38-1.21l1.293-.97c.363-.271.527-.734.417-1.173L6.963 3.102a1.125 1.125 0 00-1.091-.852H4.5A2.25 2.25 0 002.25 4.5v2.25z",
"cloud": "M2.25 15a4.5 4.5 0 004.5 4.5H18a3.75 3.75 0 001.332-7.257 3 3 0 00-3.758-3.848 5.25 5.25 0 00-10.233 2.33A4.502 4.502 0 002.25 15z",
"tv": "M6 20.25h12m-7.5-3v3m3-3v3m-10.125-3h17.25c.621 0 1.125-.504 1.125-1.125V4.875c0-.621-.504-1.125-1.125-1.125H3.375c-.621 0-1.125.504-1.125 1.125v11.25c0 .621.504 1.125 1.125 1.125z",
"pulse": "M3 12h4l3-8 4 16 3-8h4",
};

// ---------- helpers ----------
const app = document.getElementById("app");
const esc = (v) => String(v ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);
const icon = (name, cls = "") => `<svg class="pk-icon${cls ? " " + cls : ""}" viewBox="0 0 24 24" aria-hidden="true"><path d="${ICONS[name] || ICONS.box}"/></svg>`;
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
  if (s < 60) return "seit eben";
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
const plural = (n, one, many) => `${n} ${n === 1 ? one : many}`;
const byName = (a, b) => String(a.name || "").localeCompare(String(b.name || ""), "de", { numeric: true });

// ---------- blocks ----------
// Tones of badges, notes and bars: "" (grey, blue for a note), "green", "yellow", "red", "blue".
const tone = (block, t) => block + (t ? ` ${block}--${t}` : "");
// pill: a state as a word; busy = a job that runs right now.
const pill = (text, t = "", busy = false) => `<span class="${tone("pk-badge", t)}${busy ? " pk-badge--busy" : ""}">${esc(text)}</span>`;
// tip: the short hint and the name of a control that only shows a symbol.
const tip = (text) => `data-pk-tip="${esc(text)}" aria-label="${esc(text)}"`;

// bar draws a value of 0 … 100 % with its number; t = the tone of the bar.
function bar(p, t = "", title = "") {
  if (!isNum(p)) return `<div class="pk-usage"><div class="pk-bar"></div><span>—</span></div>`;
  const w = Math.max(0, Math.min(100, p));
  return `<div class="pk-usage"${title ? ` data-pk-tip="${esc(title)}"` : ""}><div class="${tone("pk-bar", t)}" style="--pk-value:${w.toFixed(1)}%"><span></span></div><span>${Math.round(p)}${NNBSP}%</span></div>`;
}
// usageTone: yellow from 80 %, red from 90 %. A threshold set for the device wins: limits =
// {warn, crit} (a missing one is not set), or the state of the check as a string.
function usageTone(p, limits) {
  if (typeof limits === "string" && limits) return { crit: "red", warn: "yellow" }[limits] || "";
  const { warn, crit } = limits && (isNum(limits.warn) || isNum(limits.crit)) ? limits : { warn: 80, crit: 90 };
  return isNum(crit) && p >= crit ? "red" : isNum(warn) && p >= warn ? "yellow" : "";
}
const usageBar = (used, total, limits) => (total ? bar(pct(used, total), usageTone(pct(used, total), limits), `${fmtBytes(used)} von ${fmtBytes(total)}`) : bar(null));
// pctBar draws a percentage where high is bad, levelBar one where low is bad (battery, toner).
const pctBar = (p, title = "", limits = "") => bar(p, usageTone(p, limits), title);
const levelBar = (p, title = "", state = "") => bar(p, state ? usageTone(p, state) : p <= 10 ? "red" : p <= 25 ? "yellow" : "", title);

// pageHead: title and sub are HTML; back = [path, label].
const pageHead = (title, sub = "", actions = "", back = null) => `<div class="pk-pagehead"><div>${back ? `<a class="pk-back" href="${esc(back[0])}" data-go>${icon("back")} ${esc(back[1])}</a>` : ""}<h1>${title}</h1>${sub ? `<p class="pk-break--any">${sub}</p>` : ""}</div>${actions ? `<div class="pk-actions">${actions}</div>` : ""}</div>`;
// empty says what belongs here and offers the first step (text and action are HTML).
const empty = (title, text = "", action = "", ic = "archive") => `<div class="pk-empty">${icon(ic)}<div>${title ? `<b>${esc(title)}</b>` : ""}${text ? `<p>${text}</p>` : ""}</div>${action}</div>`;
// callout: a note on the page (text and actions are HTML); red ones are announced.
const callout = (t, title, text, actions = "") => `<div class="${tone("pk-note", t)}"${t === "red" ? ' role="alert"' : ""}><div>${title ? `<b>${esc(title)}</b>` : ""}${text}</div>${actions ? `<div class="pk-actions">${actions}</div>` : ""}</div>`;
const loadingPanel = (text = "Wird geladen") => `<div class="pk-panel"><div class="pk-actions" role="status"><span class="pk-spinner"></span> ${esc(text)}</div></div>`;
const codeBlock = (text) => `<div class="pk-command"><pre>${esc(text)}</pre><button class="pk-iconbtn" type="button" data-pk-copy ${tip("Kopieren")}>${icon("copy")}</button></div>`;
const copyValue = (text, mono = true) => `<span class="pk-copyvalue"><span${mono ? ' class="pk-mono"' : ""}>${esc(text)}</span><button class="pk-iconbtn" type="button" data-pk-copy="${esc(text)}" data-pk-tip="Kopieren" aria-label="${esc(text)} kopieren">${icon("copy")}</button></span>`;

// ---------- toasts ----------
const toast = (text, kind = "ok") => pk95ui.toast(kind === "error" ? "error" : "success", text);
const toastErr = (e) => { if (!e.demo) toast(e.message || String(e), "error"); }; // the demo's refusal was already shown

// ---------- dialogs ----------
// Only the X and the buttons close a dialog (pk95-ui.js); with changed input it asks first.
// dialogHTML builds head, body and foot; title is text, body and foot are HTML.
function dialogHTML({ title, body = "", foot = "" }) {
  const id = "dlg-" + rid();
  return `<div class="pk-dialog__head"><h2 class="pk-dialog__title" id="${id}">${esc(title)}</h2><button type="button" class="pk-iconbtn" data-pk-close aria-label="Schließen">${icon("x")}</button></div>
    <div class="pk-dialog__body pk-stack">${body}</div>${foot ? `<div class="pk-dialog__foot">${foot}</div>` : ""}`;
}
// openDialog shows html (dialogHTML, maybe within a form); it leaves the page when it is closed.
function openDialog(html, cls = "") {
  const d = document.createElement("dialog");
  d.className = "pk-dialog" + (cls ? " " + cls : "");
  d.innerHTML = html;
  const title = qs(".pk-dialog__title", d);
  if (title) d.setAttribute("aria-labelledby", title.id);
  d.addEventListener("close", () => setTimeout(() => d.remove(), 0));
  document.body.append(d);
  d.showModal();
  return d;
}
// plainText turns the HTML of a text into words, for places that show text only.
function plainText(html) {
  const t = document.createElement("template");
  t.innerHTML = html;
  return t.content.textContent;
}
// confirmDialog asks before something happens; tone "red" removes for good, "" is everything else.
const confirmDialog = ({ title, text = "", button = "Löschen", tone: t = "red" }) => pk95ui.confirm({ title, text: plainText(text), button, tone: t === "red" ? "red" : "blue" });

// ---------- unsaved input ----------
// A live refresh, a lost connection or an ended sign-in must not take away what somebody typed.
// The dialogs note it themselves; a form on a page (inside #page) does after its first change,
// until saved(form). The selects, dates and numbers of the kit report a choice with an event of their own.
const saved = (form) => { if (form) delete form.dataset.dirty; };
for (const ev of ["input", "change"]) document.addEventListener(ev, (e) => {
  const form = e.target.closest && e.target.closest("#page form");
  if (form && !form.hasAttribute("data-no-dirty")) form.dataset.dirty = "1";
});
// markDirty: something in the form around el changed without an input (a row was added or removed).
const markDirty = (el) => { const f = el.closest("form"); if (f) f.dataset.dirty = "1"; };
const unsaved = () => !!document.querySelector("dialog[open][data-dirty], #page form[data-dirty]");

// ---------- forms ----------
// field(spec) renders one form field. spec: {name, label, type, value, hint, hintHTML, options, required, placeholder,
// wide, mono, list, step, min, max, rows, autocomplete, button}. Its error stands in the slot [data-error].
function field(f) {
  const id = "f-" + f.name, wrap = `pk-field${f.wide ? " pk-form__wide" : ""}`;
  const hint = f.hint ? `<span class="pk-help" id="${id}-hint">${f.hintHTML ? f.hint : esc(f.hint)}</span>` : "";
  const slot = `<span class="pk-error" id="${id}-error" data-error="${esc(f.name)}" hidden></span>`;
  const label = (tag, attr = "") => `<${tag} class="pk-label${f.required ? " pk-label--required" : ""}"${attr}>${esc(f.label)}</${tag}>`;
  const common = `id="${id}" name="${esc(f.name)}"${f.required ? ' aria-required="true"' : ""}${f.hint ? ` aria-describedby="${id}-hint"` : ""}${f.placeholder ? ` placeholder="${esc(f.placeholder)}"` : ""}`;
  const cls = `class="pk-input${f.mono ? " pk-mono" : ""}"`;
  let input = "";
  switch (f.type) {
    case "select":
      input = `<select ${cls} ${common}>${(f.options || []).map((o) => {
        const [v, l, dis] = Array.isArray(o) ? o : [o, o];
        return `<option value="${esc(v)}"${String(v) === String(f.value ?? "") ? " selected" : ""}${dis ? " disabled" : ""}>${esc(l)}</option>`;
      }).join("")}</select>`;
      break;
    case "checkbox":
      return `<div class="${wrap}" data-field="${esc(f.name)}"><label class="pk-check"><input type="checkbox" id="${id}" name="${esc(f.name)}"${f.value ? " checked" : ""}><span>${esc(f.label)}${f.hint ? `<small>${f.hintHTML ? f.hint : esc(f.hint)}</small>` : ""}</span></label>${slot}</div>`;
    case "radio":
      return `<fieldset class="pk-group pk-field pk-form__wide" data-field="${esc(f.name)}">${f.label ? label("legend") : ""}<div class="pk-stack">${(f.options || []).map(([v, l, h]) =>
        `<label class="pk-check"><input type="radio" name="${esc(f.name)}" value="${esc(v)}"${String(v) === String(f.value) ? " checked" : ""}><span>${esc(l)}${h ? `<small>${esc(h)}</small>` : ""}</span></label>`).join("")}</div>${hint}${slot}</fieldset>`;
    case "textarea":
      input = `<textarea ${cls} ${common} rows="${f.rows || 3}">${esc(f.value)}</textarea>`;
      break;
    case "html":
      return `<div class="${wrap}" data-field="${esc(f.name || "")}">${f.html}${f.name && !f.html.includes(`data-error="${f.name}"`) ? slot : ""}</div>`;
    default:
      input = `<input type="${f.type || "text"}" ${cls} ${common} value="${esc(f.value)}" autocomplete="${f.autocomplete || "off"}"${["min", "max", "step", "list"].filter((k) => f[k] !== undefined && f[k] !== "").map((k) => ` ${k}="${esc(f[k])}"`).join("")} spellcheck="false">`;
  }
  if (f.button) input = `<div class="pk-inputrow">${input}<button type="button" class="pk-btn pk-btn--plain" data-fbtn="${esc(f.name)}">${esc(f.button)}</button></div>`;
  return `<div class="${wrap}" data-field="${esc(f.name)}">${label("label", ` for="${id}"`)}${input}${hint}${slot}</div>`;
}

// formValues reads the named controls of a form: checkbox → bool, number → number (empty = 0).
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

// describeBy adds or removes id in aria-describedby.
function describeBy(el, id, on) {
  const ids = (el.getAttribute("aria-describedby") || "").split(/\s+/).filter((x) => x && x !== id);
  if (on) ids.push(id);
  if (ids.length) el.setAttribute("aria-describedby", ids.join(" ")); else el.removeAttribute("aria-describedby");
}
// showErrors puts the errors of err.fields below their fields and all others into the note
// [data-form-error] of the form (without one: a toast). null clears them.
function showErrors(root, err) {
  qsa("[data-error]", root).forEach((slot) => {
    slot.hidden = true; slot.textContent = "";
    qsa(`[aria-describedby~="${CSS.escape(slot.id)}"]`, root).forEach((el) => { describeBy(el, slot.id, false); el.removeAttribute("aria-invalid"); });
  });
  const box = qs("[data-form-error]", root);
  if (box) { box.hidden = true; box.textContent = ""; }
  if (!err || err.demo) return;
  const rest = [];
  let first = null;
  for (const [k, msg] of Object.entries(err.fields || {})) {
    const slot = qs(`[data-error="${CSS.escape(k)}"]`, root);
    if (!slot) { rest.push(msg); continue; }
    if (!slot.id) slot.id = "err-" + rid();
    slot.innerHTML = `${icon("warn")}<span>${esc(msg)}</span>`;
    slot.hidden = false;
    const el = qs("input, select, textarea", slot.closest("[data-field]") || slot.parentNode);
    if (el) { el.setAttribute("aria-invalid", "true"); describeBy(el, slot.id, true); }
    first = first || el || slot;
  }
  if (!first && !rest.length) rest.push(err.message);
  if (rest.length) {
    if (box) { box.textContent = rest.join(" "); box.hidden = false; } else toast(rest.join(" "), "error");
  }
  const see = first || (box && !box.hidden ? box : null);
  if (!see) return;
  for (let sec = see.closest("details"); sec; sec = sec.parentNode.closest("details")) sec.open = true;
  see.scrollIntoView({ block: "nearest" });
  if (first && first.focus) first.focus({ preventScroll: true });
}
const formError = () => `<div class="pk-note pk-note--red pk-form__wide" role="alert" data-form-error hidden></div>`;
// stripErr removes the section prefix ("notify.", "general." …) of field names, so that errors
// of a request with several sections land at the plain field names of one form.
function stripErr(err, prefix) {
  if (!err || !err.fields) return err;
  const f = {};
  for (const [k, v] of Object.entries(err.fields)) f[k.startsWith(prefix + ".") ? k.slice(prefix.length + 1) : k] = v;
  return Object.assign(new Error(err.message), { fields: f, status: err.status });
}

// busy marks a button while fn runs; its width stays.
async function busy(btn, fn) {
  if (btn && btn.disabled) return undefined;
  if (btn) { btn.setAttribute("aria-busy", "true"); btn.disabled = true; }
  try { return await fn(); }
  finally { if (btn) { btn.removeAttribute("aria-busy"); btn.disabled = false; } }
}
// run is busy with a toast at the end: okText, or the error.
async function run(btn, fn, okText) {
  try { const r = await busy(btn, fn); if (okText) toast(okText); return r; }
  catch (e) { toastErr(e); }
}

// formDialog opens a dialog with fields; submit(values, dialog) may throw (the errors are shown and
// the dialog stays) or return false to keep it open. text and extra are HTML.
// focusFirst starts in the first field of a dialog: one to type in, else the chosen option.
function focusFirst(d) {
  if (d.contains(document.activeElement) && document.activeElement.matches("input, select, textarea, .pk-combo__button")) return;
  const all = [...qsa(".pk-dialog__body :is(input:not([type=hidden], [type=checkbox], [type=radio]), select, textarea)", d),
    ...qsa(".pk-dialog__body input[type=radio]:checked", d), ...qsa(".pk-dialog__body :is(input, .pk-btn)", d)];
  qsa("textarea", d).forEach((x) => { x.setSelectionRange(0, 0); x.scrollTop = 0; });
  for (const x of all) { x.focus(); if (d.contains(document.activeElement) && !document.activeElement.matches("[data-pk-close]")) return; }
}
function formDialog({ title, text, tone: t = "", fields, submit, button = "Speichern", cls = "wide", extra = "", onMount, extraButtons = "" }) {
  const d = openDialog(`<form method="dialog" novalidate>${dialogHTML({
    title,
    body: `${text ? `<p class="pk-muted">${text}</p>` : ""}${formError()}<div class="pk-form">${fields.map(field).join("")}</div>${extra}`,
    foot: `${extraButtons ? `<div class="pk-actions mo-foot-left">${extraButtons}</div>` : ""}<button class="pk-btn pk-btn--plain" type="button" data-pk-close>Abbrechen</button><button class="pk-btn${t === "red" ? " pk-btn--red" : ""}" type="submit">${esc(button)}</button>`,
  })}</form>`, /wide/.test(cls) ? "pk-dialog--wide" : cls);
  const form = qs("form", d);
  form.onsubmit = async (e) => {
    e.preventDefault();
    try {
      showErrors(d, null);
      const r = await busy(qs('button[type="submit"]', form), () => submit(formValues(form), d));
      if (r !== false) d.close();
    } catch (err) { showErrors(d, err); }
  };
  if (onMount) onMount(d);
  focusFirst(d);
  setTimeout(() => { if (d.open) focusFirst(d); }); // the kit moves a file field into its frame, which takes the focus away
  return d;
}

// ---------- refresh ----------
// sortsOf reads how the person sorted the tables of root (by data-table), applySorts sorts them again.
const sortsOf = (root) => qsa("table[data-table] th[aria-sort]", root).map((th) => [th.closest("table").dataset.table, th.cellIndex, th.getAttribute("aria-sort")]);
const applySorts = (root, sorts) => sorts.forEach(([id, i, dir]) => qsa(`table[data-table="${CSS.escape(id)}"]`, root).forEach((t) => pk95ui.sort(t, i, dir)));
// keepView runs draw, which replaces the content of root, and keeps what the person had there: the
// keyboard focus with the cursor in a field, the opened <details data-keep> and the order of the tables.
// The focused control is found again by its data-fk, else by its link or its data attribute (what it does).
function keepView(root, draw) {
  const open = new Map(qsa("details[data-keep]", root).map((x) => [x.dataset.keep, x.open]));
  const ae = document.activeElement, had = ae && ae !== root && root.contains(ae);
  const at = had && (["data-fk", "href"].find((n) => ae.hasAttribute(n)) || ae.getAttributeNames().find((n) => n.startsWith("data-")));
  const sel = at && `[${at}="${CSS.escape(ae.getAttribute(at))}"]`, nth = at ? qsa(sel, root).indexOf(ae) : 0;
  // selectionStart is null for fields without a text cursor (number, date, checkbox)
  const cursor = had && typeof ae.selectionStart === "number" ? [ae.selectionStart, ae.selectionEnd, ae.selectionDirection] : null;
  const sorts = sortsOf(root);
  draw();
  applySorts(root, sorts);
  qsa("details[data-keep]", root).forEach((x) => { if (open.has(x.dataset.keep)) x.open = open.get(x.dataset.keep); });
  const n = at && qsa(sel, root)[nth];
  if (!n) return;
  n.focus({ preventScroll: true });
  if (cursor && typeof n.selectionStart === "number") n.setSelectionRange(...cursor);
}
