function FileAjax( data, url, success,Authorization) {
    var xmlHttp = new XMLHttpRequest();
    xmlHttp.open("post", url, false);
    if(Authorization!=''){
        xmlHttp.setRequestHeader('Authorization', Authorization);
    }
    xmlHttp.onreadystatechange = function () {
        if (xmlHttp.status == 200) {
            var result = JSON.parse(this.responseText);
            var status = this.status
            success(result, status);
        }
    };
    xmlHttp.send(data);
}

onmessage = function (evt) {
    var data = evt.data;
    console.log(data)
    //传递的参数
    var projectID = data.projectID
    var chunkCount = data.chunkCount
    var chunkSize = data.chunkSize
    var file = data.file
    var filename = data.filename
    var filesize = data.filesize
    var uploadUrl = data.uploadUrl
    var start = 0;
    var end;
    var index = 0;
    while (start < filesize) {
        end = start + chunkSize;
        if (end > filesize) {
            end = filesize;
        }
        var chunk = file.slice(start, end); //切割文件    
        var formData = new FormData();
        formData.append("file", chunk, filename);
        formData.append("chunkCount", chunkCount)
        formData.append("chunkIndex", index);
        formData.append("projectID", projectID);
        //上传文件
        FileAjax(formData, uploadUrl, function (result, status) {
            var code = 0;
            var percent = 0;
            if (result.code == 0) {
                percent = parseInt((parseInt(formData.get("chunkIndex")) + 1) * 100 / chunkCount);
            } else {
                filesize = -1;
                code = -1
            }
            self.postMessage({ code: code, percent: percent });
        },data.Authorization)
        start = end;
        index++;
    }
}
