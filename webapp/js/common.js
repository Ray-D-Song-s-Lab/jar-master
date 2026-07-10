$(function () {
    UseDialog();
    UseForm();
})


function GetUrlParam(name) {
    var reg = new RegExp("(^|&)" + name + "=([^&]*)(&|$)"); //构造一个含有目标参数的正则表达式对象
    var Url = window.location.href;

    if (Url.indexOf("?") > 0)
        Url = "&" + Url.substr(Url.indexOf("?") + 1);

    var r = Url.match(reg); //匹配目标参数
    if (r != null) return unescape(r[2]);
    return ''; //返回参数值
}

function GetUrlParamV2(name) {
    var reg = new RegExp("(^|&)" + name + "=([^&]*)(&|$)"); //构造一个含有目标参数的正则表达式对象
    var Url = window.location.href;

    if (Url.indexOf("?") > 0)
        Url = "&" + Url.substr(Url.indexOf("?") + 1);

    var r = Url.match(reg); //匹配目标参数
    if (r != null) return decodeURI(r[2]);
    return ''; //返回参数值
}

function getCurrentIP(){
    var currentIP = window.location.hostname;
    var deviceID = sessionStorage.getItem("deviceID");
    if(deviceID!=null && deviceID!='localhost'){
       var deviceInfo = JSON.parse(sessionStorage.getItem("deviceInfo"));
       const url = new URL(deviceInfo.deviceVisitAddress);
       currentIP = url.hostname
    }
    return currentIP;
}

function GetHeadInfo() {
    var headinfo = {
        "Content-Type": "application/json;charset=uft-8"
    };
    var deviceID = sessionStorage.getItem("deviceID")
    if(deviceID!=null && deviceID!='localhost'){
        var deviceInfo = JSON.parse(sessionStorage.getItem("deviceInfo"));
        var base = new base64Handle();
        var Authorization = 'Basic '+base.encode(deviceInfo.deviceUserName+':'+deviceInfo.devicePassword);
        headinfo.Authorization = Authorization;
    }
    return headinfo;
}

function GetLocalHeadInfo() {
    var headinfo = {
        "Content-Type": "application/json;charset=uft-8"
    };
    return headinfo;
}

function GetFormHeadInfo() {
    var headinfo = {

    };
    var deviceID = sessionStorage.getItem("deviceID")
    if(deviceID!=null && deviceID!='localhost'){
        var deviceInfo = JSON.parse(sessionStorage.getItem("deviceInfo"));
        var base = new base64Handle();
        var Authorization = 'Basic '+base.encode(deviceInfo.deviceUserName+':'+deviceInfo.devicePassword);
        headinfo.Authorization = Authorization;
    }
    return headinfo;
}

function GetAuthorization() {
    var Authorization = "";
    var deviceID = sessionStorage.getItem("deviceID")
    if(deviceID!=null && deviceID!='localhost'){
        var deviceInfo = JSON.parse(sessionStorage.getItem("deviceInfo"));
        var base = new base64Handle();
        Authorization = 'Basic '+base.encode(deviceInfo.deviceUserName+':'+deviceInfo.devicePassword);
    }
    return Authorization;
}

function HttpPost(JsonData, Url, SucessFunctionName) {
    if (Url.indexOf("?") < 0)
        Url = Url + "?t=" + Math.random();
    else
        Url = Url + "&t=" + Math.random();

    $.ajax({
        url: GetRootPath() + Url,
        type: "POST",
        headers: GetHeadInfo(),
        data: JsonData,
        dataType: 'json',
        complete: function () { },
        success: SucessFunctionName,
        error: function (XMLHttpRequest, textStatus, errorThrown) {
            //var strLog = "详细错误：" + XMLHttpRequest.responseText;                //writeFile("c:\\qd.log", strLog);
            ///alert(errorThrown + ";详细错误：" + XMLHttpRequest.responseText);
        }
    });
}

function HttpPost_Sync(JsonData, Url, SucessFunctionName) {
    if (Url.indexOf("?") < 0)
        Url = Url + "?t=" + Math.random();
    else
        Url = Url + "&t=" + Math.random();

    $.ajax({
        async :false,
        url: GetRootPath() + Url,
        type: "POST",
        headers: GetHeadInfo(),
        data: JsonData,
        dataType: 'json',
        complete: function () { },
        success: SucessFunctionName,
        error: function (XMLHttpRequest, textStatus, errorThrown) {
            //var strLog = "详细错误：" + XMLHttpRequest.responseText;                //writeFile("c:\\qd.log", strLog);
            ///alert(errorThrown + ";详细错误：" + XMLHttpRequest.responseText);
        }
    });
}

function HttpPost_Sync_Local(JsonData, Url, SucessFunctionName) {
    if (Url.indexOf("?") < 0)
        Url = Url + "?t=" + Math.random();
    else
        Url = Url + "&t=" + Math.random();

    $.ajax({
        async :false,
        url: GetLocalRootPath() + Url,
        type: "POST",
        headers: GetLocalHeadInfo(),
        data: JsonData,
        dataType: 'json',
        complete: function () { },
        success: SucessFunctionName,
        error: function (XMLHttpRequest, textStatus, errorThrown) {
            //var strLog = "详细错误：" + XMLHttpRequest.responseText;                //writeFile("c:\\qd.log", strLog);
            ///alert(errorThrown + ";详细错误：" + XMLHttpRequest.responseText);
        }
    });
}


function HttpForm(FormData, Url, SucessFunctionName) {
    if (Url.indexOf("?") < 0)
        Url = Url + "?t=" + Math.random();
    else
        Url = Url + "&t=" + Math.random();

    $.ajax({
        url: GetRootPath() + Url,
        type: "POST",
        headers: GetFormHeadInfo(),
        data: FormData,
        dataType: 'json',
        cache: false, // 不缓存
        processData: false, // jQuery不要去处理发送的数据
        contentType: false, // jQuery不要去设置
        complete: function () { },
        success: SucessFunctionName,
        error: function (XMLHttpRequest, textStatus, errorThrown) {
            //var strLog = "详细错误：" + XMLHttpRequest.responseText;                //writeFile("c:\\qd.log", strLog);
            ///alert(errorThrown + ";详细错误：" + XMLHttpRequest.responseText);
        }
    });
}

function getNewGuid() {
    var date = new Date();
    var dateGuid = convertDateToString(date);
    var randomGuid = 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, function(c) {
        var r = Math.random() * 16 | 0,
            v = c == 'x' ? r : (r & 0x3 | 0x8);
        return v.toString(16);
    })
    return dateGuid + randomGuid;
}

function convertDateToString(now) {
    var year = now.getFullYear();
    var month = (now.getMonth() + 1).toString();
    var day = (now.getDate()).toString();
    var hour = (now.getHours()).toString();
    var minute = (now.getMinutes()).toString();
    var second = (now.getSeconds()).toString();
    if (month.length == 1) {
        month = "0" + month;
    }
    if (day.length == 1) {
        day = "0" + day;
    }
    if (hour.length == 1) {
        hour = "0" + hour;
    }
    if (minute.length == 1) {
        minute = "0" + minute;
    }
    if (second.length == 1) {
        second = "0" + second;
    }
    var dateTime = year + month + day + hour + minute + second;
    return dateTime;
}

function sleep(delay) {
    var start = (new Date()).getTime();
    while ((new Date()).getTime() - start < delay) {
        continue;
    }
}

function base64Handle() {
    // private property
    _keyStr = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/=";

    // public method for encoding
    this.encode = function(input) {
        var output = "";
        var chr1, chr2, chr3, enc1, enc2, enc3, enc4;
        var i = 0;
        input = _utf8_encode(input);
        while (i < input.length) {
            chr1 = input.charCodeAt(i++);
            chr2 = input.charCodeAt(i++);
            chr3 = input.charCodeAt(i++);
            enc1 = chr1 >> 2;
            enc2 = ((chr1 & 3) << 4) | (chr2 >> 4);
            enc3 = ((chr2 & 15) << 2) | (chr3 >> 6);
            enc4 = chr3 & 63;
            if (isNaN(chr2)) {
                enc3 = enc4 = 64;
            } else if (isNaN(chr3)) {
                enc4 = 64;
            }
            output = output +
                _keyStr.charAt(enc1) + _keyStr.charAt(enc2) +
                _keyStr.charAt(enc3) + _keyStr.charAt(enc4);
        }
        return output;
    }

    // public method for decoding
    this.decode = function(input) {
        var output = "";
        var chr1, chr2, chr3;
        var enc1, enc2, enc3, enc4;
        var i = 0;
        input = input.replace(/[^A-Za-z0-9\+\/\=]/g, "");
        while (i < input.length) {
            enc1 = _keyStr.indexOf(input.charAt(i++));
            enc2 = _keyStr.indexOf(input.charAt(i++));
            enc3 = _keyStr.indexOf(input.charAt(i++));
            enc4 = _keyStr.indexOf(input.charAt(i++));
            chr1 = (enc1 << 2) | (enc2 >> 4);
            chr2 = ((enc2 & 15) << 4) | (enc3 >> 2);
            chr3 = ((enc3 & 3) << 6) | enc4;
            output = output + String.fromCharCode(chr1);
            if (enc3 != 64) {
                output = output + String.fromCharCode(chr2);
            }
            if (enc4 != 64) {
                output = output + String.fromCharCode(chr3);
            }
        }
        output = _utf8_decode(output);
        return output;
    }

    // private method for UTF-8 encoding
    _utf8_encode = function(string) {
        string = string.replace(/\r\n/g, "\n");
        var utftext = "";
        for (var n = 0; n < string.length; n++) {
            var c = string.charCodeAt(n);
            if (c < 128) {
                utftext += String.fromCharCode(c);
            } else if ((c > 127) && (c < 2048)) {
                utftext += String.fromCharCode((c >> 6) | 192);
                utftext += String.fromCharCode((c & 63) | 128);
            } else {
                utftext += String.fromCharCode((c >> 12) | 224);
                utftext += String.fromCharCode(((c >> 6) & 63) | 128);
                utftext += String.fromCharCode((c & 63) | 128);
            }

        }
        return utftext;
    }

    // private method for UTF-8 decoding
    _utf8_decode = function(utftext) {
        var string = "";
        var i = 0;
        var c = c1 = c2 = 0;
        while (i < utftext.length) {
            c = utftext.charCodeAt(i);
            if (c < 128) {
                string += String.fromCharCode(c);
                i++;
            } else if ((c > 191) && (c < 224)) {
                c2 = utftext.charCodeAt(i + 1);
                string += String.fromCharCode(((c & 31) << 6) | (c2 & 63));
                i += 2;
            } else {
                c2 = utftext.charCodeAt(i + 1);
                c3 = utftext.charCodeAt(i + 2);
                string += String.fromCharCode(((c & 15) << 12) | ((c2 & 63) << 6) | (c3 & 63));
                i += 3;
            }
        }
        return string;
    }
}


