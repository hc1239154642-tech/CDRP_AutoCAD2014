; CAD Drawing Repair Pro / AutoCAD 2014 / R3 FIELD TEST
; Core-console compatible: NO ActiveX, no vla-, no vlax- calls.
; Supported write: local SHX STYLE main/big, simple TEXT/MTEXT/ATTRIB/ATTDEF.
; XREF direct Saved Path supports guarded -XREF Path (interactive testing needed).
; Tianzheng objects are SCAN ONLY. The controller edits COPIES.

(defun cdrp:str (x)
  (cond ((null x) "") ((= (type x) 'STR) x) (T (vl-princ-to-string x))))

(defun cdrp:escape (s / i ch out)
  (setq s (cdrp:str s) i 1 out "")
  (while (<= i (strlen s))
    (setq ch (substr s i 1)
          out (strcat out
            (cond ((= ch "\\") "\\\\")
                  ((= ch (chr 9)) "\\t")
                  ((= ch (chr 10)) "\\n")
                  ((= ch (chr 13)) "\\r")
                  (T ch))))
    (setq i (1+ i)))
  out)

(defun cdrp:log (fields / s field)
  (setq s "")
  (foreach field fields
    (setq s (strcat s (if (= s "") "" (chr 9)) (cdrp:escape field))))
  (write-line s *cdrp:logfile*))

(defun cdrp:status (name / ext)
  (setq ext (vl-filename-extension (cdrp:str name)))
  (setq ext (if ext (strcase ext) ""))
  (cond ((= (cdrp:str name) "") "NONE")
        ((member ext '(".TTF" ".TTC" ".OTF")) "UNVERIFIED_TTF")
        ((findfile name) "FOUND")
        ((= ext ".SHX") "MISSING_SHX")
        (T "UNKNOWN")))

(defun cdrp:styles (/ entry name flags main big)
  (setq entry (tblnext "STYLE" T))
  (while entry
    (setq name (cdr (assoc 2 entry)) flags (cdr (assoc 70 entry))
          main (cdr (assoc 3 entry)) big (cdr (assoc 4 entry)))
    (cdrp:log (list "STYLE" name main big (cdrp:status main)
                    (cdrp:status big)
                    (if (/= 0 (logand 16 (if flags flags 0))) "XREF_DEPENDENT" "LOCAL")))
    (setq entry (tblnext "STYLE"))))

(defun cdrp:owner (name)
  (cond ((wcmatch (strcase name) "*MODEL_SPACE") "MODEL")
        ((wcmatch (strcase name) "*PAPER_SPACE*") "PAPER")
        (T (strcat "BLOCK:" name))))

(defun cdrp:subclasses (ed / item out value)
  (setq out "")
  (foreach item ed
    (if (and (= (car item) 100) (= (type (cdr item)) 'STR))
      (progn
        (setq value (cdr item))
        (setq out (strcat out (if (= out "") "" ",") value)))))
  out)

(defun cdrp:xdata-apps (en / data item out value)
  (setq out "")
  (setq data (vl-catch-all-apply 'entget (list en '("*"))))
  (if (not (vl-catch-all-error-p data))
    (foreach item data
      (if (= (car item) 1001)
        (progn
          (setq value (cdr item))
          (if (= (type value) 'STR)
            (setq out (strcat out (if (= out "") "" ",") value)))))))
  out)

(defun cdrp:proxy-bytes (ed / item total hex-length valid)
  ; DXF 310 values are hexadecimal text: two characters represent one byte.
  (setq total 0 valid T)
  (foreach item ed
    (if (= (car item) 310)
      (if (= (type (cdr item)) 'STR)
        (progn
          (setq hex-length (strlen (cdr item)))
          (if (= (rem hex-length 2) 0)
            (setq total (+ total (fix (/ hex-length 2.0))))
            (setq valid nil)))
        (setq valid nil))))
  (if valid (itoa total) "UNKNOWN"))

(defun cdrp:text-or-unknown (ed owner en / typ han txt width cls apps bytes reason)
  (setq typ (cdr (assoc 0 ed)) han (cdr (assoc 5 ed)))
  (cond
    ((member typ '("TEXT" "MTEXT" "ATTRIB" "ATTDEF"))
      (if (and (= typ "MTEXT") (assoc 3 ed))
        (cdrp:log (list "UNSUPPORTED" owner han typ
                        (cdrp:subclasses ed) (cdrp:xdata-apps en)
                        (cdrp:proxy-bytes ed) "MULTICHUNK_MTEXT_SCAN_ONLY"))
        (progn
          (setq txt (cdr (assoc 1 ed)) width (cdr (assoc 41 ed)))
          (cdrp:log (list "TEXT" owner han typ txt
                          (if width (rtos width 2 12) "") typ)))))
    ((or (= typ "ACAD_TABLE") (= typ "ACAD_PROXY_ENTITY")
         (wcmatch typ "TCH_*,AEC_*"))
      (setq cls (cdrp:subclasses ed)
            apps (cdrp:xdata-apps en)
            bytes (cdrp:proxy-bytes ed)
            reason (cond ((= typ "ACAD_TABLE") "TABLE_READ_ONLY")
                         ((and (= typ "ACAD_PROXY_ENTITY")
                               (or (wcmatch (strcase cls) "*TCH*,*TIANZHENG*")
                                   (wcmatch (strcase apps) "*TCH*,*TIANZHENG*")))
                          "TIANZHENG_PROXY_READ_ONLY")
                         ((= typ "ACAD_PROXY_ENTITY") "PROXY_READ_ONLY")
                         ((wcmatch typ "TCH_*") "TIANZHENG_OBJECT_READ_ONLY")
                         ((wcmatch typ "AEC_*") "AEC_OBJECT_READ_ONLY")
                         (T "CUSTOM_OBJECT_READ_ONLY")))
      (cdrp:log (list "UNSUPPORTED" owner han typ cls apps bytes reason)))))

(defun cdrp:num (ed code default)
  (if (assoc code ed) (rtos (cdr (assoc code ed)) 2 12) default))
(defun cdrp:point (pt)
  (if pt (strcat (rtos (car pt) 2 12) ","
                 (rtos (cadr pt) 2 12) ","
                 (rtos (caddr pt) 2 12)) ""))
(defun cdrp:insert-report (ed owner / ext filters spatial settings item)
  (if (= (cdr (assoc 0 ed)) "INSERT")
    (progn
      (setq ext (cdr (assoc 360 ed))
            filters (if ext (dictsearch ext "ACAD_FILTER"))
            spatial (if filters (dictsearch (cdr (assoc -1 filters)) "SPATIAL")))
      ; The spatial filter's persistent geometry is stable across sessions.
      ; DXF entity names are process-local and must not enter the fingerprint.
      (if spatial
        (progn
          (setq settings nil)
          (foreach item spatial
            (if (/= (type (cdr item)) 'ENAME) (setq settings (cons item settings))))
          (cdrp:log (list "XCLIP" (cdr (assoc 5 ed))
                           (vl-prin1-to-string (reverse settings))))))
      (cdrp:log (list "INSERT" owner (cdr (assoc 5 ed)) (cdr (assoc 2 ed))
                    (cdrp:point (cdr (assoc 10 ed)))
                    (cdrp:num ed 41 "1.000000000000")
                    (cdrp:num ed 42 "1.000000000000")
                    (cdrp:num ed 43 "1.000000000000")
                    (cdrp:num ed 50 "0.000000000000"))))))

(defun cdrp:blocks (/ entry name flags path owner be en ed typ)
  (setq entry (tblnext "BLOCK" T))
  (while entry
    (setq name (cdr (assoc 2 entry)) flags (cdr (assoc 70 entry))
          path (cdr (assoc 1 entry)))
    (if (/= 0 (logand 12 (if flags flags 0)))
      (cdrp:log (list "XREF" name path
                      (if (vl-string-search "|" name) "NESTED" "DIRECT")
                      (itoa (if flags flags 0))))
      (progn
        (setq owner (cdrp:owner name)
              be (tblobjname "BLOCK" name)
              en (if be (entnext be) nil))
        (while en
          (setq ed (entget en) typ (cdr (assoc 0 ed)))
          (if (= typ "ENDBLK")
            (setq en nil)
            (progn (cdrp:text-or-unknown ed owner en)
                    (cdrp:insert-report ed owner)
                   (setq en (entnext en)))))))
    (setq entry (tblnext "BLOCK"))))

; Enumerate candidate SHX from AutoCAD's configured support paths, without
; ActiveX/COM. Directory API errors are caught; scan does not modify DWG.
(defun cdrp:split-semicolon (value / at out)
  (setq out nil value (cdrp:str value))
  (while (setq at (vl-string-search ";" value))
    (setq out (cons (substr value 1 at) out)
          value (substr value (+ at 2))))
  (reverse (cons value out)))

(defun cdrp:font-candidates (/ names seen raw paths dir listed filename resolved count)
  (setq names '("txt.shx" "simplex.shx" "romans.shx" "romand.shx"
                "isocp.shx" "gbcbig.shx" "hztxt.shx" "hzfs.shx"
                "gbenor.shx" "tssdeng.shx")
        raw (getenv "ACAD")
        paths (cdrp:split-semicolon raw)
        seen nil count 0)
  ; The standard txt.shx directory is a fallback if ACAD is unavailable.
  (setq resolved (findfile "txt.shx"))
  (if resolved (setq paths (cons (vl-filename-directory resolved) paths)))
  (foreach dir paths
    (if (and (< count 1200) (/= dir ""))
      (progn
        (setq listed (vl-catch-all-apply 'vl-directory-files (list dir "*.shx" 1)))
        (if (not (vl-catch-all-error-p listed))
          (foreach filename listed
            (if (< count 1200)
              (progn
                (setq names (cons filename names))
                (setq count (1+ count)))))))))
  (foreach filename names
    (if (not (member (strcase filename) seen))
      (progn
        (setq seen (cons (strcase filename) seen)
              resolved (findfile filename))
        (if resolved (cdrp:log (list "FONT_AVAILABLE" filename resolved))))))
  T)

(defun cdrp:scan ()
  (cdrp:styles)
  (cdrp:font-candidates)
  (cdrp:blocks)
  (cdrp:log (list "PLOT_MODE" (if (= (getvar "PSTYLEMODE") 1) "ctb" "stb")))
  (cdrp:log (list "RESULT" "SCANNED"))
  T)

(defun cdrp:replace-code (ed code value / item)
  (setq item (assoc code ed))
  (if item (subst (cons code value) item ed) (append ed (list (cons code value)))))

; Font rule: STYLE, MAIN/BIG, exact old filename, new SHX filename.
(defun cdrp:font-check (rule / sty role old new ent ed data flags code)
  (setq sty (nth 0 rule) role (nth 1 rule) old (nth 2 rule) new (nth 3 rule)
        code (if (= role "BIG") 4 3) data (tblsearch "STYLE" sty)
        ent (tblobjname "STYLE" sty) ed (if ent (entget ent) nil))
  (cond ((not (member role '("MAIN" "BIG"))) "BAD_FONT_ROLE")
        ((or (null data) (null ed)) "FONT_STYLE_NOT_FOUND")
        ((/= 0 (logand 16 (if (assoc 70 data) (cdr (assoc 70 data)) 0))) "XREF_STYLE_PROTECTED")
        ((/= (cdrp:str (cdr (assoc code ed))) old) "FONT_CHANGED_FROM_SCAN")
        ((/= (strcase (vl-filename-extension new)) ".SHX") "ONLY_SHX_WRITE_TESTED")
        ((null (findfile new)) "TARGET_SHX_NOT_FOUND")
        (T nil)))

(defun cdrp:text-check (rule / han typ expected replacement oldwidth newwidth ent ed actual width)
  (setq han (nth 0 rule) typ (nth 1 rule)
        expected (nth 2 rule) replacement (nth 3 rule)
        oldwidth (nth 4 rule) newwidth (nth 5 rule)
        ent (handent han) ed (if ent (entget ent) nil))
  (cond ((null ed) "TEXT_HANDLE_NOT_FOUND")
        ((/= (cdrp:str (cdr (assoc 0 ed))) typ) "TEXT_TYPE_CHANGED")
        ((not (member typ '("TEXT" "MTEXT" "ATTRIB" "ATTDEF"))) "TEXT_TYPE_UNSUPPORTED")
        ((and (= typ "MTEXT") (assoc 3 ed)) "MULTICHUNK_MTEXT_PROTECTED")
        ((/= (cdrp:str (cdr (assoc 1 ed))) expected) "TEXT_CHANGED_FROM_SCAN")
        ((or (vl-string-search "%<" expected) (vl-string-search "%<" replacement)) "FIELD_PROTECTED")
        ((> (strlen replacement) 240) "TEXT_TOO_LONG_SAFE_LIMIT")
        ((and (= typ "MTEXT")
              (or (vl-string-search "{" expected) (vl-string-search "}" expected)
                  (vl-string-search "{" replacement) (vl-string-search "}" replacement)))
         "MTEXT_FORMAT_PROTECTED")
        ((and (not (= typ "MTEXT"))
              (or (vl-string-search "\\P" replacement)
                  (vl-string-search (chr 10) replacement))) "TEXT_NEWLINE_NOT_ALLOWED")
        ((and (/= newwidth "")
              (not (member typ '("TEXT" "ATTRIB" "ATTDEF")))) "WIDTH_TYPE_UNSUPPORTED")
        ((and (/= newwidth "")
              (/= (if (assoc 41 ed) (rtos (cdr (assoc 41 ed)) 2 12) "1.000000000000") oldwidth))
         "WIDTH_CHANGED_FROM_SCAN")
        ((and (/= newwidth "")
              (or (<= (atof newwidth) 0.0) (> (atof newwidth) 100.0))) "WIDTH_OUT_OF_RANGE")
        (T nil)))

(defun cdrp:apply-font (rule / sty role new code ent ed)
  (setq sty (nth 0 rule) role (nth 1 rule) new (nth 3 rule)
        code (if (= role "BIG") 4 3) ent (tblobjname "STYLE" sty)
        ed (entget ent))
  (if (entmod (cdrp:replace-code ed code new))
    (progn (cdrp:log (list "FONT_CHANGED" sty role (nth 2 rule) new)) T)
    nil))

(defun cdrp:apply-text (rule / han typ val width ent ed)
  (setq han (nth 0 rule) typ (nth 1 rule) val (nth 3 rule)
        width (nth 5 rule) ent (handent han) ed (entget ent))
  (setq ed (cdrp:replace-code ed 1 val))
  (if (/= width "") (setq ed (cdrp:replace-code ed 41 (atof width))))
  (if (entmod ed)
    (progn (entupd ent)
           (cdrp:log (list "TEXT_CHANGED" han typ (nth 2 rule) val)) T)
    nil))

(defun cdrp:xref-check (rule / name typ old new data flags size-check)
  (setq name (nth 0 rule) typ (nth 1 rule) old (nth 2 rule) new (nth 3 rule)
        data (tblsearch "BLOCK" name)
        flags (if data (cdr (assoc 70 data)) 0))
  (cond ((null data) "XREF_NAME_NOT_FOUND")
        ((/= typ "DIRECT") "NESTED_XREF_PROTECTED")
        ((vl-string-search "|" name) "NESTED_XREF_PROTECTED")
        ((= 0 (logand 12 flags)) "NOT_AN_XREF")
        ((/= (cdrp:str (cdr (assoc 1 data))) old) "XREF_PATH_CHANGED_FROM_SCAN")
        ((/= (strcase (vl-filename-extension new)) ".DWG") "XREF_TARGET_NOT_DWG")
        ((not (findfile new)) "XREF_TARGET_NOT_FOUND")
        (T
          (setq size-check (cdrp_xref_check_size name new))
          (cond ((= size-check "OK") nil) (size-check size-check) (T "XREF_FRAME_SIZE_UNKNOWN")))))

; Match all candidates before writing. Unmeasurable candidates prevent a
; unique match, since they could also have the original frame's dimensions.
(defun cdrp:xref-select (rule / prefix candidate candidate-rule why matched count unknown mismatch fatal)
  (setq prefix (list (nth 0 rule) (nth 1 rule) (nth 2 rule)) count 0)
  (foreach candidate (cdddr rule)
    (setq candidate-rule (append prefix (list candidate))
          why (cdrp:xref-check candidate-rule))
    (cond
      ((not why) (setq matched candidate-rule count (1+ count)))
      ((wcmatch why "XREF_FRAME_SIZE_UNKNOWN*") (setq unknown why))
      ((wcmatch why "XREF_FRAME_SIZE_MISMATCH*") (setq mismatch why))
      (T (setq fatal why))))
  (cond
    (fatal fatal)
    ((> count 1) "XREF_FRAME_SIZE_AMBIGUOUS")
    (unknown unknown)
    ((= count 1) matched)
    (T (if mismatch mismatch "XREF_FRAME_SIZE_UNKNOWN"))))

; 2014 documented -XREF Path option, changes only the saved path of the
; existing XREF definition. No detach/attach, no transform modifications.
(defun cdrp:apply-xref (rule / name old new data saved)
  (setq name (nth 0 rule) old (nth 2 rule) new (nth 3 rule))
  ; AutoCAD 2014 requires COMMAND to be called directly from this function.
  ; cdrp:run catches errors from cdrp:apply and records a failed result.
  (command "_.-XREF" "_Path" name new)
  (setq data (tblsearch "BLOCK" name)
        saved (cdrp:str (cdr (assoc 1 data))))
  ; CAD may normalize the requested path. The controller verifies its
  ; destination after reopen before marking this copy successful.
  (if (or (null data)
          (= saved "")
          (and (= saved old) (/= (strcase saved) (strcase new))))
    (progn (cdrp:log (list "ERROR" "XREF_REPATH_NOT_CONFIRMED" name)) nil)
    (progn
      (cdrp:log (list "XREF_TARGET" name new))
      (cdrp:log (list "XREF_CHANGED" name old saved)) T)))

; Validate the COMPLETE batch before any entmod. Save only if all edits succeed.
(defun cdrp:apply (font-rules text-rules xref-rules / rule why ok eligible changed)
  (setq ok T)
  (foreach rule font-rules
    (setq why (cdrp:font-check rule))
    (if why (progn (cdrp:log (list "ERROR" why (nth 0 rule))) (setq ok nil))))
  (foreach rule text-rules
    (setq why (cdrp:text-check rule))
    (if why (progn (cdrp:log (list "ERROR" why (nth 0 rule))) (setq ok nil))))
  (foreach rule xref-rules
    (setq why (cdrp:xref-select rule))
    (cond
      ((listp why) (setq eligible (cons why eligible)))
      ((wcmatch why "XREF_FRAME_SIZE_*")
       (cdrp:log (list "XREF_SKIPPED" (nth 0 rule) why)))
      (T (cdrp:log (list "ERROR" why (nth 0 rule))) (setq ok nil))))
  (setq changed (or font-rules text-rules eligible))
  (if (and ok changed)
    (progn
      (foreach rule font-rules
        (if (not (cdrp:apply-font rule)) (setq ok nil)))
      (foreach rule text-rules
        (if (not (cdrp:apply-text rule)) (setq ok nil)))
      (foreach rule (reverse eligible)
        (if (and ok (not (cdrp:apply-xref rule))) (setq ok nil)))
      (if ok
        (progn
          (command "_.QSAVE")
          (if (= (getvar "DBMOD") 0)
            (cdrp:log (list "SAVED" "COMMAND_COMPLETED"))
            (progn (cdrp:log (list "ERROR" "DRAWING_STILL_MODIFIED_AFTER_SAVE"))
                   (setq ok nil)))))))
  (cdrp:log (list "RESULT" (cond ((not ok) "FAILED") (changed "APPLIED") (T "SKIPPED"))))
  ok)

; The user-facing CDRP_SCAN command also works in interactive AutoCAD 2014.
(defun cdrp:wrong-version ()
  (cdrp:log (list "ERROR" "REQUIRES_AUTOCAD_2014" (getvar "ACADVER")))
  (cdrp:log (list "RESULT" "FAILED"))
  nil)

(defun cdrp:run (mode logfile font-rules text-rules xref-rules / result)
  (setq *cdrp:logfile* (open logfile "w"))
  (if (null *cdrp:logfile*)
    (progn (princ "\nCDRP ERROR: logfile cannot be opened.") nil)
    (progn
      (cdrp:log (list "BEGIN" "CDRP_2014_TEST_0.1.5" mode
                      (getvar "DWGPREFIX") (getvar "DWGNAME")
                      (getvar "ACADVER")))
      (setq result
        (vl-catch-all-apply
          (if (/= (substr (getvar "ACADVER") 1 4) "19.1")
            'cdrp:wrong-version
            (if (= mode "SCAN") 'cdrp:scan 'cdrp:apply))
          (if (/= (substr (getvar "ACADVER") 1 4) "19.1")
            '()
            (if (= mode "SCAN") '() (list font-rules text-rules xref-rules)))))
      (if (vl-catch-all-error-p result)
        (progn (cdrp:log (list "ERROR" "FATAL" (vl-catch-all-error-message result)))
               (cdrp:log (list "RESULT" "FAILED")) (setq result nil)))
      (close *cdrp:logfile*)
      (setq *cdrp:logfile* nil)
      (princ "\nCDRP: check task report.")
      result)))

(defun c:CDRP_SCAN (/ report)
  ; A scan report is later bound to the saved DWG path/hash by the controller.
  ; Never scan an unsaved in-memory document and label it as the on-disk file.
  (if (or (= (getvar "DWGTITLED") 0) (/= (getvar "DBMOD") 0))
    (princ "\nCDRP STOP: drawing has unsaved changes. Save DWG first, then run CDRP_SCAN again.")
    (progn
      (setq report (strcat (getvar "DWGPREFIX") (getvar "DWGNAME") ".cdrp.tsv"))
      (cdrp:run "SCAN" report '() '() '())
      (princ "\nCDRP: import this scan report only for the saved DWG.")))
  (princ))

(princ "\nCDRP AutoCAD 2014 R3 FIELD TEST loaded. Command: CDRP_SCAN")
(princ)
